package figdesc

import (
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/sarielhp/relatex/internal/mediamodel"
)

func raceAsset(data, mimeType string) (string, map[string]any) {
	original := mediamodel.Encoded([]byte(data), mimeType)
	sha := original["sha256"].(string)
	return sha, map[string]any{"schema_version": mediamodel.MediaVersion, "sha256": sha,
		"representations": map[string]any{"original": original}}
}

// raceFigureDocument has two figures with the same source stem and different extensions, so their
// file names collide until nameFigures keeps the extension in each key.
func raceFigureDocument() map[string]any {
	firstSHA, first := raceAsset("first picture", "image/png")
	secondSHA, second := raceAsset("second picture", "image/svg+xml")
	image := func(id, asset, source string) map[string]any {
		return map[string]any{"type": "image", "id": id, "asset": asset, "source": source}
	}
	return map[string]any{
		"assets":      map[string]any{"items": map[string]any{firstSHA: first, secondSHA: second}},
		"block_order": []any{"p1", "p2"},
		"nodes": map[string]any{
			"p1": map[string]any{"id": "p1", "type": "paragraph", "children": []any{},
				"content": []any{image("i1", firstSHA, "figures/one/plot.png")}},
			"p2": map[string]any{"id": "p2", "type": "paragraph", "children": []any{},
				"content": []any{image("i2", secondSHA, "figures/two/plot.svg")}},
		},
	}
}

func TestConcurrentFigureNamingAndSidecarReads(t *testing.T) {
	document := raceFigureDocument()
	figures := Figures("../../..", document)
	if len(figures) != 2 {
		t.Fatalf("figures = %+v", figures)
	}
	keys := []string{figures[0].Key, figures[1].Key}
	if keys[0] != "plot.png" || keys[1] != "plot.svg" {
		t.Fatalf("duplicate stems named %v", keys)
	}
	sidecar, err := Parse("[figs.\"plot.png\"]\nalt = \"A plot.\"\n[figs.\"plot.svg\"]\nlong = \"Two plots.\"\n")
	if err != nil {
		t.Fatal(err)
	}
	wantKeys := strings.Join(sidecar.Keys(), ",")
	wantBytes := string(sidecar.Bytes())
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 50 {
				got := Figures("../../..", document)
				if len(got) != 2 || got[0].Key != keys[0] || got[1].Key != keys[1] {
					t.Errorf("concurrent figures = %+v", got)
					return
				}
				if names := strings.Join(sidecar.Keys(), ","); names != wantKeys {
					t.Errorf("Keys = %q; want %q", names, wantKeys)
					return
				}
				if text := string(sidecar.Bytes()); text != wantBytes {
					t.Error("Bytes changed while being read")
					return
				}
				if entry := sidecar.Entries["plot.png"]; entry == nil || entry.Alt != "A plot." {
					t.Errorf("plot.png entry = %+v", entry)
					return
				}
			}
		})
	}
	wg.Wait()
}

func TestConcurrentSidecarWrites(t *testing.T) {
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			path := filepath.Join(t.TempDir(), FileName)
			sidecar, err := Read(path)
			if err != nil {
				t.Errorf("Read missing sidecar: %v", err)
				return
			}
			if sidecar.Exists() || len(sidecar.Entries) != 0 {
				t.Error("a missing sidecar is not empty")
				return
			}
			if putErr := sidecar.PutDraft(Entry{Key: "plot", Alt: "A plot.", Model: "model-a", SHA256: "sha"}); putErr != nil {
				t.Errorf("PutDraft: %v", putErr)
				return
			}
			if writeErr := sidecar.Write(); writeErr != nil {
				t.Errorf("Write: %v", writeErr)
				return
			}
			reopened, err := Read(path)
			if err != nil {
				t.Errorf("Read after Write: %v", err)
				return
			}
			if entry := reopened.Entries["plot"]; entry == nil || entry.Alt != "A plot." || entry.Provenance != Model {
				t.Errorf("entry after write = %+v", entry)
				return
			}
			accepted, err := reopened.Accept("plot", "2026-12-03")
			if err != nil || !accepted {
				t.Errorf("Accept = %v, %v", accepted, err)
				return
			}
			if saveErr := reopened.Write(); saveErr != nil {
				t.Errorf("Write after Accept: %v", saveErr)
				return
			}
			final, err := Read(path)
			if err != nil {
				t.Errorf("Read after Accept: %v", err)
				return
			}
			if entry := final.Entries["plot"]; entry == nil || entry.Provenance != Reviewed || entry.Reviewed != "2026-12-03" {
				t.Errorf("accepted entry = %+v", entry)
				return
			}
			if !strings.Contains(string(final.Bytes()), `provenance = "reviewed"`) {
				t.Error("the written sidecar lacks its provenance")
			}
		})
	}
	wg.Wait()
}

func TestMalformedAndMissingSidecars(t *testing.T) {
	for _, text := range []string{
		"[figs.disk\n",
		"[figs.disk]\nalt = \"unterminated\n",
		"[other]\nkey = \"value\"\n",
		"[figs.disk]\ndecorative = \"yes\"\n",
		"[figs.disk]\nunknown = \"value\"\n",
	} {
		if _, err := Parse(text); err == nil {
			t.Errorf("accepted malformed sidecar %q", text)
		}
	}
	path := filepath.Join(t.TempDir(), FileName)
	sidecar, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if sidecar.Exists() || len(sidecar.Entries) != 0 || len(sidecar.Keys()) != 0 {
		t.Errorf("missing sidecar = %+v", sidecar)
	}
}

func TestFigureKeyCollisionsAcrossExtensions(t *testing.T) {
	doc := raceFigureDocument()
	nodes := doc["nodes"].(map[string]any)
	for _, item := range []struct{ id, source, mime string }{
		{"p3", "plot.png.svg", "image/svg+xml"},
		{"p4", "plot.png.svg.png", "image/png"},
	} {
		digest, asset := raceAsset(item.source, item.mime)
		doc["assets"].(map[string]any)["items"].(map[string]any)[digest] = asset
		nodes[item.id] = map[string]any{"id": item.id, "type": "paragraph", "children": []any{}, "content": []any{
			map[string]any{"type": "image", "id": "i" + item.id, "asset": digest, "source": item.source}}}
	}
	sidecar, err := Parse(EntryHeader("plot.png") + "\nalt = \"First plot.\"\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, order := range [][]any{{"p1", "p2", "p3", "p4"}, {"p4", "p3", "p2", "p1"}} {
		doc["block_order"] = order
		for _, figures := range [][]*Figure{Figures("../../..", doc), Occurrences("../../..", doc)} {
			if len(figures) != 4 {
				t.Fatal(figures)
			}
			for _, f := range figures {
				if f.Key != filepath.Base(f.File) {
					t.Errorf("%s assigned to %s", f.Key, f.File)
				}
			}
			summary, fields := ComputeApplications(figures, sidecar)
			if summary.Applied != 1 || fields["i1"].Alt != "First plot." {
				t.Errorf("one entry applied to %v", fields)
			}
		}
	}
}
