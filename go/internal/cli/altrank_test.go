package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/alttext"
	"github.com/sarielhp/relatex/internal/ojson"
)

func TestRankNeedsFreshConsentAndExplicitConfiguration(t *testing.T) {
	t.Setenv("LITELLM_KEY", "fake")
	t.Setenv("RELATEX_DESCRIBER_ENDPOINT", "http://unused.invalid")
	settings := altSettings{command: []string{"draft"}, model: "draft", uploads: true}
	request := rankRequest{upload: true, limit: 2, startAt: 7}
	for _, endpoint := range []string{"", "http://unused.invalid"} {
		settings.endpoint = endpoint
		if message := failure(func() { rankReviewer(settings, request) }); !strings.Contains(message, "alt_text.endpoint") {
			t.Fatal("accepted implicit service or model", message)
		}
	}
	settings.models = []string{"reviewer"}
	settings.keyFile = "nonexistent-key"
	if got := rankReviewer(settings, rankRequest{}); got.AllowUpload || got.Assess != nil || got.Model != "reviewer" {
		t.Fatal("unsafe default")
	}
	settings.keyFile = ""
	request.model = "different"
	if got := rankReviewer(settings, request); !got.AllowUpload || got.Assess == nil || got.Model != "different" || got.Endpoint != settings.endpoint || got.StartAt != 7 {
		t.Fatal("incorrect service")
	}
}

func TestRankReportsKeepReasonsAndUnassessedSeparate(t *testing.T) {
	q := alttext.QualityReview{Model: "critic", Endpoint: "http://private.invalid"}
	result := alttext.Ranking{Ranked: 1, Requests: 1, Rows: []alttext.Priority{
		{Rank: 1, Key: "rate", Position: 2, Alt: "The line rises.", Details: "It rises to nine.", Origin: "export", Location: "main.tex:7", Panel: "(b) After", Finding: alttext.Finding{
			Issue: "misleading", Quote: "rises", Reason: "Curve falls.", Action: "Check direction."}},
		{Key: "next\x1b", Position: 1, Finding: alttext.Finding{Issue: "pending"}},
	}}
	report := rankReport(q, result)
	text := rankHuman(report)
	for _, want := range []string{"new attempts 1", "1. rate", "main.tex:7", "(b) After", "rises", "Found in Alternative text, Details", "Curve falls.", "Check direction.", "Outside the ranked list", "1 without a conclusive assessment", "--allow-upload"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in %s", want, text)
		}
	}
	data := ojson.Pretty(report)
	if !strings.Contains(string(data), `"quote_location": "Alternative text, Details"`) {
		t.Errorf("missing both fields from JSON: %s", data)
	}
	if !json.Valid(data) || strings.Contains(string(data), q.Endpoint) || strings.Contains(text, "\x1b") || strings.Contains(text, "2. next") {
		t.Fatal(text, string(data))
	}
}

func TestRankCommandRecognizesFlagsBeforeConversion(t *testing.T) {
	if message := failure(func() {
		commandResult("alt", "rank", t.TempDir(), "--figure", "map", "--limit", "1", "--start-at", "3", "--output", t.TempDir(), "--report")
	}); !strings.Contains(message, "No conversion") {
		t.Fatal(message)
	}
}

func TestRankContinuationGuidance(t *testing.T) {
	status, _, message := run(t, "alt", "rank", "--start-at", "0")
	if status != 2 || !strings.Contains(message, "--start-at must be positive") {
		t.Fatal(status, message)
	}
	q := alttext.QualityReview{AllowUpload: true}
	for _, next := range []int{0, 7} {
		report := rankReport(q, alttext.Ranking{NextOccurrence: next})
		text := rankHuman(report)
		if report.Get("next_occurrence") != next || strings.Contains(text, "--start-at 7") != (next > 0) {
			t.Fatal(next, text)
		}
	}
}

func TestRankRejectsBlankScopeBeforeReadingProduct(t *testing.T) {
	for _, flag := range []string{"--figure", "--model", "--output"} {
		for _, args := range [][]string{{flag, ""}, {flag + "="}, {flag, " \t"}} {
			cmd := append([]string{"alt", "rank", t.TempDir(), "--allow-upload"}, args...)
			status, _, message := run(t, cmd...)
			if status != 2 || !strings.Contains(message, flag) || !strings.Contains(message, "blank") {
				t.Errorf("%q: status %d, %s", args, status, message)
			}
		}
	}
	status, _, message := run(t, "alt", "rank", "", "--output", t.TempDir(), "--allow-upload")
	if status != 2 || !strings.Contains(message, "directory") || !strings.Contains(message, "blank") {
		t.Error(status, message)
	}
}

func TestRankReportsDraftEvenWhenAdequate(t *testing.T) {
	result := alttext.Ranking{Rows: []alttext.Priority{
		{Key: "chart", Position: 1, Provenance: "model", Alt: "A chart.", Finding: alttext.Finding{Issue: "adequate"}},
		{Key: "map", Position: 2, Provenance: "reviewed", Alt: "A map.", Finding: alttext.Finding{Issue: "adequate"}},
	}}
	report := rankReport(alttext.QualityReview{}, result)
	text := rankHuman(report)
	if report.Get("draft_occurrences") != 1 || !strings.Contains(text, "Occurrences using an unapproved draft · 1") ||
		!strings.Contains(text, "chart (occurrence 1) · adequate · unapproved draft") || strings.Contains(text, "map (occurrence 2) · adequate · unapproved") {
		t.Fatal(text)
	}
}
