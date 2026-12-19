package alttext

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDescribeFigureRetriesAndFallback(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("Authorization") != "Bearer secret-key" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		var req map[string]any
		_ = json.NewDecoder(r.Body).Decode(&req)
		if calls <= 3 {
			// First model exhausts token budget on attempts 1..3
			_ = json.NewEncoder(w).Encode(map[string]any{
				"choices": []map[string]any{{"finish_reason": "length", "message": map[string]any{"content": ""}}},
			})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"finish_reason": "stop", "message": map[string]any{"content": "A geometric diagram of two intervals."}}},
		})
	}))
	defer srv.Close()

	img := filepath.Join(t.TempDir(), "fig.png")
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewGray(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(img, picture.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := DescribeFigure(DescribeConfig{
		Endpoint:    srv.URL,
		Key:         "secret-key",
		Models:      []string{"model-a", "model-b"},
		FirstEffort: "low",
		HTTPClient:  srv.Client(),
	}, "Describe this figure.", img)
	if err != nil {
		t.Fatalf("DescribeFigure failed: %v", err)
	}
	if res.AnsweredBy != "model-b" || res.Text != "A geometric diagram of two intervals." || len(res.AttemptErrors) != 3 {
		t.Fatalf("unexpected result: %+v", res)
	}
}

func TestPrepareDescribePromptCapsGeometry(t *testing.T) {
	var b strings.Builder
	b.WriteString("Intro\nGeometry of the figure:\n")
	for range 250 {
		b.WriteString("line\n")
	}
	b.WriteString("\nTail paragraph.")
	got := PrepareDescribePrompt(b.String(), "")
	if !strings.Contains(got, "50 more geometry lines left out") || !strings.HasSuffix(got, "\n\nTail paragraph.") {
		t.Fatalf("unexpected capped prompt: %q", got[len(got)-120:])
	}
}
