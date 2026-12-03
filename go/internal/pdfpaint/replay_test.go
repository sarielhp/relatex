package pdfpaint

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/paintmodel"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// TestReplay replays the paint captures and validations Ruby made on the probe corpus
// (scratchpad paint_dump.rb) and compares the results byte for byte. It runs only when
// RELATEX_PAINT_DUMP names the dump directory.
func TestReplay(t *testing.T) {
	dump := os.Getenv("RELATEX_PAINT_DUMP")
	if dump == "" {
		t.Skip("RELATEX_PAINT_DUMP is not set")
	}
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("RELATEX_RUNS_DIR", t.TempDir())
	files, err := filepath.Glob(filepath.Join(dump, os.Getenv("RELATEX_PAINT_ONLY")+"*", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(files)
	for _, path := range files {
		call := load(t, path)
		started := time.Now()
		actual := replay(root, call)
		seconds := time.Since(started).Seconds()
		expected := outcome(call)
		name := strings.TrimPrefix(path, dump+"/")
		if expected != actual {
			t.Errorf("%s: differs\n  ruby: %.300s\n  go:   %.300s", name, expected, actual)
			continue
		}
		if kind := call["kind"]; kind == "tables" || kind == "text" {
			t.Logf("%s: identical (ruby %.2fs, go %.2fs)", name, paintNumber(call, "seconds"), seconds)
		}
	}
}

func load(t *testing.T, path string) map[string]any {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	value, err := canonjson.Decode(file)
	if err != nil {
		t.Fatal(err)
	}
	return value.(map[string]any)
}

func outcome(call map[string]any) string {
	if failure, ok := call["failure"]; ok {
		return "FAILURE " + failure.(string)
	}
	return marshal(call["result"])
}

func marshal(value any) string {
	data, err := canonjson.Marshal(value)
	if err != nil {
		return "MARSHAL " + err.Error()
	}
	return string(bytes.TrimSpace(data))
}

// replay runs one call in Go: its result as canonical JSON, or FAILURE and the message.
func replay(root string, call map[string]any) (result string) {
	defer describeFailure(&result)
	input := call["input"].(map[string]any)
	switch call["kind"].(string) {
	case "tables":
		tables, err := ReadTables(root, input["reading"].(map[string]any), input["document"].(map[string]any))
		if err != nil {
			panic(err)
		}
		capture, err := CaptureTableEntries(input["pdf"].(string), tables)
		if err != nil {
			panic(err)
		}
		if capture.Proof == nil {
			return marshal(nil)
		}
		record, err := capture.Proof.Map()
		if err != nil {
			panic(err)
		}
		return marshal(record)
	case "text":
		paint, _, err := ReadTextPaint(input["pdf"].(string), input["media_groups"] == true)
		if err != nil {
			panic(err)
		}
		return marshal(paint.Map())
	case "pdf_media":
		return marshal(paintmodel.PDFMedia(input["document"].(map[string]any)))
	case "validate:Relatex::PDFTablePaint":
		if err := paintmodel.ValidateTables(root, input["document"].(map[string]any)); err != nil {
			panic(err)
		}
		return marshal(nil)
	case "validate:Relatex::PDFTextPaint":
		if err := paintmodel.ValidateText(input["document"].(map[string]any)); err != nil {
			panic(err)
		}
		return marshal(nil)
	}
	return "UNKNOWN " + call["kind"].(string)
}

// describeFailure turns a panic of the replayed call into its outcome.
func describeFailure(result *string) {
	recovered := recover()
	if recovered == nil {
		return
	}
	if failure, ok := recovered.(stagefail.Failure); ok {
		*result = "FAILURE " + failure.Message
	} else {
		*result = fmt.Sprintf("PANIC %v", recovered)
	}
}
