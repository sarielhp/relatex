package synctexout

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/bundle"
	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/sourcemap"
	"github.com/sarielhp/relatex/internal/zgzip"
)

// TestCorpusWordSynctex is the before/after oracle of the typed inputs (architecture plan F4): for every
// store bundle (RELATEX_SYNCTEX_STORES, a glob of json/document.json files) and every cached source map
// (RELATEX_SYNCTEX_MAPS, a glob of source-map.json.zst files), it writes one line per input and mode to
// RELATEX_SYNCTEX_OUT: the word SyncTeX's digest, size and report, or the failure. Mode "map" reads the
// source map's own pages, as every conversion does; mode "layout" drops them and reads the layout's
// pages, the path no stored map takes. Two runs (before and after a change) must write the same file.
func TestCorpusWordSynctex(t *testing.T) {
	out := os.Getenv("RELATEX_SYNCTEX_OUT")
	if out == "" {
		t.Skip("RELATEX_SYNCTEX_OUT is not set")
	}
	every, _ := strconv.Atoi(os.Getenv("RELATEX_SYNCTEX_EVERY"))
	every = max(every, 1)
	root, _ := filepath.Abs("../../..")
	scratch := t.TempDir()
	lines := []string{}
	for index, path := range corpusPaths(os.Getenv("RELATEX_SYNCTEX_STORES")) {
		if index%every == 0 {
			lines = append(lines, corpusBundle(root, path, scratch)...)
		}
	}
	for index, path := range corpusPaths(os.Getenv("RELATEX_SYNCTEX_MAPS")) {
		if index%every == 0 {
			lines = append(lines, corpusMap(path, scratch))
		}
	}
	if err := os.WriteFile(out, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("%d results in %s", len(lines), out)
}

func corpusPaths(pattern string) []string {
	if pattern == "" {
		return nil
	}
	paths, _ := filepath.Glob(pattern)
	sort.Strings(paths)
	return paths
}

func corpusBundle(root, path, scratch string) []string {
	var payload map[string]any
	if failure := corpusAttempt(func() { payload = bundle.Read(root, path) }); failure != "" {
		return []string{path + "\tread\tFAILED " + failure}
	}
	sourceMap, _ := payload["source_map"].(map[string]any)
	layout, _ := payload["layout"].(map[string]any)
	results := []string{path + "\tmap\t" + corpusWord(layout, sourceMap, scratch)}
	if sourceMap != nil {
		pageless := map[string]any{}
		for key, value := range sourceMap {
			if key != "pages" {
				pageless[key] = value
			}
		}
		results = append(results, path+"\tlayout\t"+corpusWord(layout, pageless, scratch))
	}
	return results
}

func corpusMap(path, scratch string) string {
	data, err := exec.Command("zstd", "-dc", path).Output()
	if err != nil {
		return path + "\tread\tFAILED " + err.Error()
	}
	parsed, err := canonjson.Decode(bufio.NewReader(bytes.NewReader(data)))
	if err != nil {
		return path + "\tread\tFAILED " + err.Error()
	}
	sourceMap := parsed.(map[string]any)
	return path + "\tmap\t" + corpusWord(map[string]any{"pdf_sha256": sourceMap["pdf_sha256"]}, sourceMap, scratch)
}

// corpusWord is the word SyncTeX of one layout and source map, as Publish writes it in word mode with the
// layout the orchestration hands it (pipeline.synctexLayout): its digest, size and report, or the failure.
func corpusWord(layout, sourceMap map[string]any, scratch string) string {
	primary := filepath.Join(scratch, "corpus.synctex.gz")
	defer func() { _ = os.Remove(primary) }()
	var report Ordered
	failure := corpusAttempt(func() {
		d := &delivery{directory: "/corpus"}
		report = d.word(corpusOptions(layout, sourceMap), primary)
	})
	if failure != "" {
		return "FAILED " + failure
	}
	compressed, err := os.ReadFile(primary)
	if err != nil {
		return "FAILED " + err.Error()
	}
	expanded, err := zgzip.Decompress(compressed, synctexMaxBytes)
	if err != nil {
		return "FAILED " + err.Error()
	}
	sum := sha256.Sum256(expanded)
	encoded, _ := canonjson.Marshal(report)
	return fmt.Sprintf("%s\t%d\t%s", hex.EncodeToString(sum[:]), len(expanded), encoded)
}

// corpusOptions is the word mode's input as the orchestration builds it.
func corpusOptions(layout, sourceMap map[string]any) Options {
	if sourceMap == nil {
		return Options{Layout: bundle.DecodePageGeometry(layout, true)}
	}
	typed, err := sourcemap.Decode(sourceMap)
	if err != nil {
		panic(err)
	}
	return Options{Layout: bundle.DecodePageGeometry(layout, !typed.HasPages), SourceMap: typed}
}

func corpusAttempt(body func()) (failure string) {
	defer func() {
		if recovered := recover(); recovered != nil {
			failure = fmt.Sprint(recovered)
		}
	}()
	body()
	return ""
}
