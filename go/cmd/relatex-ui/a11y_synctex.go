package main

import (
	"bufio"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/fspath"
)

// synctexKey is one source line; synctexIndex maps it to the pages on which it printed.
type synctexKey struct {
	file string
	line int
}

type synctexIndex map[synctexKey][]int

// synctexFilePath is STEM.synctex.gz in the product dir; for a directory target, its first *.synctex.gz.
func (a *app) synctexFilePath() string {
	return a.mainProductPath(".synctex.gz", "")
}

// synctexPages reads the gzipped native SyncTeX file at path; missing/unreadable gives empty.
func synctexPages(path string) synctexIndex {
	file, err := os.Open(path)
	if err != nil {
		return synctexIndex{}
	}
	defer func() { _ = file.Close() }()
	gz, err := gzip.NewReader(file)
	if err != nil {
		return synctexIndex{}
	}
	defer func() { _ = gz.Close() }()
	return scanSynctex(gz)
}

func scanSynctex(reader io.Reader) synctexIndex {
	state := &synctexScan{inputs: map[int]string{}, index: synctexIndex{}}
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 64<<10), 1<<20)
	for scanner.Scan() {
		state.apply(strings.TrimSuffix(scanner.Text(), "\r"))
	}
	if scanner.Err() != nil {
		return synctexIndex{}
	}
	return state.index
}

type synctexScan struct {
	inputs map[int]string
	page   int
	index  synctexIndex
}

func (s *synctexScan) apply(line string) {
	if tag, path, ok := parseSynctexInput(line); ok {
		s.inputs[tag] = path
		return
	}
	if line == "" {
		return
	}
	switch line[0] {
	case '{':
		s.page, _ = strconv.Atoi(strings.TrimSpace(line[1:]))
	case '}':
		s.page = 0
	default:
		s.record(line)
	}
}

func (s *synctexScan) record(line string) {
	if s.page <= 0 {
		return
	}
	tag, sourceLine, ok := parseSynctexRecord(line)
	if !ok {
		return
	}
	file, ok := s.inputs[tag]
	if !ok {
		return
	}
	key := synctexKey{file: file, line: sourceLine}
	// Nodes from the same page arrive together. Retain one entry per sheet.
	pages := s.index[key]
	if len(pages) == 0 || pages[len(pages)-1] != s.page {
		s.index[key] = append(pages, s.page)
	}
}

func parseSynctexInput(line string) (int, string, bool) {
	rest, ok := strings.CutPrefix(line, "Input:")
	if !ok {
		return 0, "", false
	}
	tagText, path, found := strings.Cut(rest, ":")
	tag, err := strconv.Atoi(tagText)
	if err != nil || !found || path == "" {
		return 0, "", false
	}
	return tag, synctexKeyPath(path), true
}

func synctexKeyPath(path string) string {
	if resolved, err := fspath.RealAbs(path); err == nil {
		return filepath.Clean(resolved)
	}
	if abs, err := filepath.Abs(path); err == nil {
		return filepath.Clean(abs)
	}
	return filepath.Clean(path)
}

func parseSynctexRecord(line string) (int, int, bool) {
	if len(line) < 2 || !strings.ContainsRune("[(vhxkg$r", rune(line[0])) {
		return 0, 0, false
	}
	rest := line[1:]
	comma := strings.IndexByte(rest, ',')
	if comma <= 0 {
		return 0, 0, false
	}
	tag, err := strconv.Atoi(rest[:comma])
	if err != nil {
		return 0, 0, false
	}
	digits := rest[comma+1:]
	end := 0
	for end < len(digits) && digits[end] >= '0' && digits[end] <= '9' {
		end++
	}
	if end == 0 || end >= len(digits) || (digits[end] != ':' && digits[end] != ',') {
		return 0, 0, false
	}
	sourceLine, err := strconv.Atoi(digits[:end])
	return tag, sourceLine, err == nil
}

// Prefer a printed page matching this occurrence's HTML marker. Otherwise
// keep the earliest SyncTeX page, or zero if the line is unknown.
func (x synctexIndex) page(paperDir, file string, line, hint int) int {
	if file == "" || line <= 0 {
		return 0
	}
	path := file
	if !filepath.IsAbs(path) && paperDir != "" {
		path = filepath.Join(paperDir, filepath.FromSlash(path))
	}
	pages := x[synctexKey{file: synctexKeyPath(path), line: line}]
	if len(pages) == 0 {
		return 0
	}
	if slices.Contains(pages, hint) {
		return hint
	}
	return slices.Min(pages)
}
