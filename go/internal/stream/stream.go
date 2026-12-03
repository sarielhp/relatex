// Package stream is the Go port of Relatex::Stream and Relatex::StreamExtensions: the TeX
// collector's record stream (one JSON record per line), checked line by line against
// schemas/event.schema.json and as a whole (header, terminal count, adapters, extensions).
package stream

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/schema"
	"github.com/sarielhp/relatex/internal/stagefail"
)

const (
	limit       = 256 * 1024 * 1024
	recordLimit = 1024 * 1024
)

// Stream is a validated record stream.
type Stream struct {
	Records []map[string]any
}

// Load reads and validates a stream; root is the repository root (for schemas/), stage the
// engine pass that wrote it (its exit and timeout).
func Load(path, root string, stage map[string]any) (result *Stream, err error) {
	defer stagefail.Recover(&err)
	exit, _ := stage["exit"].(int64)
	_, hasExit := stage["exit"].(int64)
	if !hasExit || exit != 0 || stage["timeout"] == true {
		stagefail.Fail("Engine did not exit successfully")
	}
	info, statErr := os.Stat(path)
	if statErr != nil {
		stagefail.Fail("%v", statErr)
	}
	if info.Size() > limit {
		stagefail.Fail("Stream size limit")
	}
	contract := loadContract(root)
	records := parse(path, contract)
	s := &Stream{Records: records}
	s.validate()
	return s, nil
}

func loadContract(root string) map[string]any {
	file, err := os.Open(filepath.Join(root, "schemas", "event.schema.json"))
	if err != nil {
		stagefail.Fail("%v", err)
	}
	defer func() { _ = file.Close() }()
	value, err := canonjson.Decode(file)
	if err != nil {
		stagefail.Fail("%v", err)
	}
	return asRecordMap(value)
}

func parse(path string, contract map[string]any) []map[string]any {
	data, err := os.ReadFile(path)
	if err != nil {
		stagefail.Fail("%v", err)
	}
	lines := [][]byte{}
	for rest := data; len(rest) > 0; {
		end := bytes.IndexByte(rest, '\n') + 1
		if end == 0 {
			end = len(rest)
		}
		lines = append(lines, rest[:end])
		rest = rest[end:]
	}
	records := make([]map[string]any, len(lines))
	failures := make([]any, len(lines))
	// The records are independent lines: they are read side by side, and the first failing one in the
	// stream's order is the one raised.
	var group sync.WaitGroup
	workers := min(runtime.NumCPU(), len(lines)/256+1)
	for worker := range workers {
		group.Go(func() {
			for index := worker; index < len(lines); index += workers {
				records[index], failures[index] = readRecord(lines[index], int64(index+1), contract)
			}
		})
	}
	group.Wait()
	for _, failure := range failures {
		if failure != nil {
			panic(failure)
		}
	}
	return records
}

// readRecord is parseRecord with its failure returned rather than raised.
func readRecord(line []byte, seq int64, contract map[string]any) (record map[string]any, failure any) {
	defer func() { failure = recover() }()
	return parseRecord(line, seq, contract), nil
}

func parseRecord(line []byte, seq int64, contract map[string]any) map[string]any {
	if !utf8.Valid(line) || len(line) > recordLimit || !bytes.HasSuffix(line, []byte("\n")) {
		stagefail.Fail("Invalid UTF-8, oversized or unterminated record")
	}
	value, err := canonjson.Decode(bytes.NewReader(line))
	if err != nil {
		stagefail.Fail("Invalid JSON: %v", err)
	}
	schema.Validate(value, contract, "$")
	record, ok := value.(map[string]any)
	if !ok || !canonjson.Equal(record["seq"], seq) {
		stagefail.Fail("Expected object with consecutive sequence")
	}
	return record
}

// Header is the stream's first record.
func (s *Stream) Header() map[string]any { return s.Records[0] }

func (s *Stream) validate() {
	records := s.Records
	if len(records) == 0 || fetchField(records[0], "kind") != "header" || fetchField(records[len(records)-1], "kind") != "end" {
		stagefail.Fail("Missing header or terminal record")
	}
	header := records[0]
	protocol := fmt.Sprint(fetchField(header, "protocol"))
	if !slices.Contains([]string{"0.1", "0.2", "0.3", "0.4", "0.5", "0.6"}, protocol) {
		stagefail.Fail("Unsupported protocol")
	}
	if protocol == "0.6" && fetchField(header, "adapter") == "external" && staleCollector(fmt.Sprint(fetchField(header, "collector"))) {
		stagefail.Fail("Stale collector stream (%s; require >= 0.6.3)", fmt.Sprint(fetchField(header, "collector")))
	}
	if len(records) > 1_600_000 {
		stagefail.Fail("Too many records")
	}
	if !canonjson.Equal(fetchField(records[len(records)-1], "records"), int64(len(records))) {
		stagefail.Fail("Incorrect terminal count")
	}
	if countKinds(records, "header", "end") != 2 {
		stagefail.Fail("Mixed or prematurely terminated streams")
	}
	if !ValidExtensions(header) {
		stagefail.Fail("Unsupported stream extension")
	}
	for _, record := range records {
		if record["code"] == "collector_error" {
			stagefail.Fail("Collector error on page %s: %s", rubyString(record["page"]), rubyString(record["message"]))
		}
	}
	s.validateRecords()
}

func (s *Stream) validateRecords() {
	candidates := map[int64]any{}
	for _, record := range s.Records {
		s.validateAdapter(record)
		switch fetchField(record, "kind") {
		case "candidate":
			id, ok := fetchField(record, "candidate").(int64)
			if _, seen := candidates[id]; !ok || id <= 0 || seen {
				stagefail.Fail("Invalid or duplicate candidate")
			}
			candidates[id] = fetchField(record, "glyphs")
		case "occurrence":
			validateOccurrence(record, candidates)
		}
	}
}

func validateOccurrence(record map[string]any, candidates map[int64]any) {
	id, _ := fetchField(record, "candidate").(int64)
	size := candidates[id]
	first, last, page := record["first"], record["last"], record["page"]
	valid := positiveInt(size) && positiveInt(first) && positiveInt(last) && positiveInt(page)
	if !valid || asInt64(first) > asInt64(last) || asInt64(last) > asInt64(size) {
		stagefail.Fail("Dangling or invalid occurrence")
	}
}

func positiveInt(value any) bool {
	switch typed := value.(type) {
	case int64:
		return typed > 0
	case canonjson.Integer:
		return typed[0] != '-'
	}
	return false
}

func fetchField(m map[string]any, key string) any {
	value, ok := m[key]
	if !ok {
		panic(stagefail.Failure{Message: fmt.Sprintf("key not found: %q", key), Lookup: true})
	}
	return value
}

func asRecordMap(value any) map[string]any {
	m, ok := value.(map[string]any)
	if !ok {
		stagefail.Fail("expected an object, got %T", value)
	}
	return m
}

func asInt64(value any) int64 {
	number, ok := value.(int64)
	if !ok {
		stagefail.Fail("expected an integer, got %T", value)
	}
	return number
}

func countKinds(records []map[string]any, kinds ...string) int {
	count := 0
	for _, record := range records {
		if slices.Contains(kinds, fmt.Sprint(fetchField(record, "kind"))) {
			count++
		}
	}
	return count
}

// rubyString formats a value as Ruby's string interpolation does for the values a record
// holds (nil prints as the empty string).
func rubyString(value any) string {
	if value == nil {
		return ""
	}
	return fmt.Sprint(value)
}

func staleCollector(version string) bool {
	parts := strings.Split(version, ".")
	if len(parts) < 3 {
		return true
	}
	major, err1 := strconv.Atoi(parts[0])
	minor, err2 := strconv.Atoi(parts[1])
	patch, err3 := strconv.Atoi(parts[2])
	if err1 != nil || err2 != nil || err3 != nil {
		return true
	}
	if major != 0 {
		return major < 0
	}
	if minor != 6 {
		return minor < 6
	}
	return patch < 3
}
