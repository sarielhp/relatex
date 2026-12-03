package sourcefonts

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/fontmodel"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// The replay compares SourceFonts with Ruby's calls dumped by the scratch script
// assets_dump.rb (RELATEX_ASSETS_DUMP). Run-dependent and excluded: the evidence directory's
// path (each evidence file is compared with it replaced), the vftovp logs' bytes.

func load(t *testing.T, path string) any {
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
	return value
}

func canonical(t *testing.T, value any) string {
	t.Helper()
	data, err := canonjson.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func failure(fn func()) (message string) {
	defer func() {
		if recovered := recover(); recovered != nil {
			caught, ok := recovered.(stagefail.Failure)
			if !ok {
				panic(recovered)
			}
			message = caught.Message
		}
	}()
	fn()
	return ""
}

func same(t *testing.T, label, expected, actual string) bool {
	t.Helper()
	if expected == actual {
		return true
	}
	at := 0
	for at < len(expected) && at < len(actual) && expected[at] == actual[at] {
		at++
	}
	from := max(at-120, 0)
	t.Errorf("%s differs at %d\n ruby: %.300s\n go:   %.300s", label, at, expected[from:], actual[from:])
	return false
}

func TestReplay(t *testing.T) {
	root := os.Getenv("RELATEX_ASSETS_DUMP")
	if root == "" {
		t.Skip("RELATEX_ASSETS_DUMP is not set")
	}
	repository, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	papers, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range papers {
		dump := filepath.Join(root, entry.Name())
		blob := func(key string) any { return load(t, filepath.Join(dump, "blobs", key+".json")) }
		calls := load(t, filepath.Join(dump, "calls.json")).(map[string]any)
		for _, value := range calls["calls"].([]any) {
			call := value.(map[string]any)
			expected, _ := call["failure"].(string)
			label := entry.Name() + " " + call["kind"].(string)
			switch call["kind"] {
			case "validate_fonts":
				document := blob(call["document"].(string)).(map[string]any)
				same(t, label, expected, failure(func() {
					if err := fontmodel.Validate(document, repository); err != nil {
						panic(err)
					}
				}))
			case "source_fonts":
				replayCapture(t, label, filepath.Join(root, "..", "probes", entry.Name()), repository, call, expected, blob)
			}
		}
	}
}

func replayCapture(t *testing.T, label, probe, repository string, call map[string]any, expected string, blob func(string) any) {
	t.Helper()
	document := blob(call["document"].(string)).(map[string]any)
	sources := []map[string]any{}
	for _, row := range call["font_sources"].([]any) {
		sources = append(sources, row.(map[string]any))
	}
	started := time.Now()
	var fonts map[string]any
	var directory string
	message := failure(func() {
		fonts, directory = Capture(filepath.Join(probe, call["pdf"].(string)), document, sources, "", repository)
	})
	if !same(t, label+" failure", expected, message) || message != "" {
		return
	}
	result := call["result"].(map[string]any)
	same(t, label, canonical(t, result["fonts"]), canonical(t, fonts))
	origins := map[string]int{}
	for _, item := range fonts["items"].([]any) {
		origins[item.(map[string]any)["origin"].(string)]++
	}
	t.Logf("%s: %d fonts %v in %.2fs", label, len(fonts["items"].([]any)), origins, time.Since(started).Seconds())
	evidence := result["evidence"].(map[string]any)
	actual := map[string]bool{}
	_ = filepath.WalkDir(directory, func(path string, entry os.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			relative, _ := filepath.Rel(directory, path)
			actual[relative] = true
		}
		return nil
	})
	for name, value := range evidence {
		if !actual[name] {
			t.Errorf("%s: evidence %s missing", label, name)
			continue
		}
		reference, isJSON := value.(map[string]any)
		if !isJSON {
			continue // vftovp's logs and property lists: bytes of the TeX tools, not of this port.
		}
		want := blob(reference["json"].(string))
		got := load(t, filepath.Join(directory, name))
		// The evidence directory is the run's: Ruby's and Go's differ by path only.
		normal := func(value any) string {
			if stage, ok := value.(map[string]any); ok {
				delete(stage, "seconds") // vftovp's run time
			}
			text := canonical(t, value)
			for _, prefix := range []string{directory} {
				text = strings.ReplaceAll(text, prefix, "<evidence>")
			}
			return text
		}
		wantText := normal(want)
		if index := strings.Index(wantText, "/evidence/"); index >= 0 {
			start := strings.LastIndex(wantText[:index], "\"") + 1
			wantText = strings.ReplaceAll(wantText, wantText[start:index+len("/evidence")], "<evidence>")
		}
		same(t, label+" evidence "+name, wantText, normal(got))
	}
	for name := range actual {
		_, ok := evidence[name]
		switch {
		case ok:
		case strings.HasSuffix(name, "-vftovp.json") || strings.HasSuffix(name, "-vftovp.log"):
			// Ruby resolved this font earlier in its process (table paint) and reused the binding
			// without rerunning vftovp; a fresh process runs it.
			t.Logf("%s: %s written fresh (Ruby reused its process cache)", label, name)
		default:
			t.Errorf("%s: evidence %s is not Ruby's", label, name)
		}
	}
}
