package pipeline

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/sarielhp/relatex/internal/ojson"
)

func TestStageCacheRejectsCorruptEntriesAndReceipts(t *testing.T) {
	cache := NewStageCache(filepath.Join(t.TempDir(), "cache"), "", "")
	key := strings.Repeat("a", 64)

	missing := filepath.Join(t.TempDir(), "missing")
	if metadata, reason := cache.validEntry(missing, key); metadata != nil || reason != "no complete cache entry" {
		t.Fatalf("validEntry(missing) = %v, %q", metadata, reason)
	}

	entry := filepath.Join(t.TempDir(), "entry")
	for name, content := range map[string]string{"truncated": "{", "array": "[]", "empty object": "{}"} {
		if err := os.RemoveAll(entry); err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(entry, "manifest.json"), content)
		metadata, reason := cache.validEntry(entry, key)
		if metadata != nil || !strings.Contains(reason, "cache rejected: ") {
			t.Fatalf("validEntry(%s) = %v, %q", name, metadata, reason)
		}
	}

	product := filepath.Join(t.TempDir(), "product")
	cache.stage(key, product, "layout", false, "", func(directory string) any {
		write(t, filepath.Join(directory, "out.txt"), "product")
		return ojson.Object{{"made", true}}
	})
	valid := filepath.Join(cache.root, key)
	if metadata, reason := cache.validEntry(valid, key); metadata == nil || reason != "" {
		t.Fatalf("validEntry(valid) = %v, %q", metadata, reason)
	}

	previous := t.TempDir()
	if metadata, reason := cache.validPrevious(previous, key); metadata != nil || reason != "" {
		t.Fatalf("validPrevious(missing receipt) = %v, %q", metadata, reason)
	}
	for name, content := range map[string]string{"truncated": "{", "array": "[]"} {
		write(t, filepath.Join(previous, "stage.json"), content)
		metadata, reason := cache.validPrevious(previous, key)
		if metadata != nil || !strings.Contains(reason, "previous stage rejected: ") {
			t.Fatalf("validPrevious(%s) = %v, %q", name, metadata, reason)
		}
	}
	write(t, filepath.Join(previous, "stage.json"), `{"status":"pending","identity":"`+key+`"}`)
	if metadata, reason := cache.validPrevious(previous, key); metadata != nil ||
		reason != "previous stage is incomplete or its identity changed" {
		t.Fatalf("validPrevious(incomplete) = %v, %q", metadata, reason)
	}
	write(t, filepath.Join(previous, "stage.json"), `{"status":"complete","identity":"`+key+`"}`)
	if metadata, reason := cache.validPrevious(previous, key); metadata != nil || reason == "" {
		t.Fatalf("validPrevious(receipt without metadata) = %v, %q", metadata, reason)
	}
}

func TestReadPlainAndReadJSONMapRejectMalformedJSON(t *testing.T) {
	malformed := filepath.Join(t.TempDir(), "records.json")
	write(t, malformed, "{")
	if message := failure(t, func() { readPlain(malformed) }); message == "" {
		t.Fatal("readPlain accepted truncated JSON")
	}
	if message := failure(t, func() { readPlain(filepath.Join(t.TempDir(), "absent.json")) }); message == "" {
		t.Fatal("readPlain accepted a missing file")
	}
	if value, ok := readJSONMap(malformed); ok || value != nil {
		t.Fatalf("readJSONMap(malformed) = %v, %t", value, ok)
	}
	if value, ok := readJSONMap(filepath.Join(t.TempDir(), "absent.json")); ok || value != nil {
		t.Fatalf("readJSONMap(missing) = %v, %t", value, ok)
	}
	write(t, malformed, `{"entries":["ok"]}`)
	if value, ok := readJSONMap(malformed); !ok || len(value) != 1 {
		t.Fatalf("readJSONMap(object) = %v, %t", value, ok)
	}
	write(t, malformed, `[]`)
	if value, ok := readJSONMap(malformed); ok || value != nil {
		t.Fatalf("readJSONMap(array) = %v, %t", value, ok)
	}

	if entries := decodeEntries([]byte(`{"entries":["ok","","../escape","nested/name"]}`)); len(entries) != 1 || entries[0] != "ok" {
		t.Fatalf("decodeEntries = %q", entries)
	}
	if entries := decodeEntries([]byte("{")); entries != nil {
		t.Fatalf("decodeEntries(malformed) = %q", entries)
	}
	if name := stageName(filepath.Join(t.TempDir(), "absent")); name != "" {
		t.Fatalf("stageName(absent) = %q", name)
	}
}

func TestConcurrentStageKeyCacheAndDeliveryHelpers(t *testing.T) {
	cache := NewStageCache(filepath.Join(t.TempDir(), "cache"), "", "")
	key := strings.Repeat("b", 64)
	product := filepath.Join(t.TempDir(), "product")
	cache.stage(key, product, "layout", false, "", func(directory string) any {
		write(t, filepath.Join(directory, "out.txt"), "product")
		return ojson.Object{{"made", true}}
	})
	entry := filepath.Join(cache.root, key)
	conversion := &conversion{
		pdf:     filepath.Join("synthetic", "paper.pdf"),
		output:  filepath.Join(t.TempDir(), "out"),
		options: Options{Formats: []string{"html", "epub", "pdf-ua", "typst-source"}, Records: t.TempDir()},
	}

	const workers = 8
	failures := make(chan string, workers)
	var group sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		group.Add(1)
		go func() {
			defer group.Done()
			for pass := 0; pass < 20; pass++ {
				if got := stageKey("layout", map[string]any{"artifacts": "synthetic"}, ojson.Object{{"version", int64(1)}},
					ojson.Object{{"sha256", "synthetic"}}); !stageKeyPattern.MatchString(got) {
					failures <- "stageKey: " + got
					return
				}
				if metadata, reason := cache.validEntry(entry, key); metadata == nil || reason != "" {
					failures <- "validEntry: " + reason
					return
				}
				if name := stageName(entry); name != "layout" {
					failures <- "stageName: " + name
					return
				}
				if got := outputKey(conversion.output); len(got) != 12 {
					failures <- "outputKey: " + got
					return
				}
				if list := conversion.deliveries(product); len(list) != 4 {
					failures <- "deliveries: " + strings.Join(deliveryNames(list), ",")
					return
				}
				if records := conversion.outputRecords(); !strings.HasSuffix(records, outputKey(conversion.output)) {
					failures <- "outputRecords: " + records
					return
				}
				if !stageRecord("stage.json") || stageRecord("index.html") {
					failures <- "stageRecord"
					return
				}
			}
		}()
	}
	group.Wait()
	close(failures)
	for failure := range failures {
		t.Error(failure)
	}
}

func deliveryNames(list []delivery) []string {
	names := make([]string, len(list))
	for i, item := range list {
		names[i] = item.name
	}
	return names
}
