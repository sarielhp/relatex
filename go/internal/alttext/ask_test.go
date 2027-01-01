package alttext

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// askRequest is the JSON body AskText sends.
type askRequest struct {
	Model           string `json:"model"`
	MaxTokens       int    `json:"max_tokens"`
	ReasoningEffort string `json:"reasoning_effort"`
	Messages        []struct {
		Role    string `json:"role"`
		Content []struct {
			Type     string `json:"type"`
			Text     string `json:"text"`
			ImageURL any    `json:"image_url"`
		} `json:"content"`
	} `json:"messages"`
}

// answer writes one stopped completion response with text.
func writeAnswer(w http.ResponseWriter, text string) {
	_ = json.NewEncoder(w).Encode(map[string]any{
		"choices": []map[string]any{{"finish_reason": "stop", "message": map[string]any{"content": text}}},
	})
}

// TestAskTextSendsTextOnlyMessage checks the request shape, effort and returned model.
func TestAskTextSendsTextOnlyMessage(t *testing.T) {
	var got askRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret-key" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decode request: %v", err)
		}
		writeAnswer(w, `{"concept":"norm"}`)
	}))
	defer srv.Close()
	res, err := AskText(DescribeConfig{
		Endpoint: srv.URL, Key: "secret-key", Models: []string{"model-a", "model-b"},
		FirstEffort: "high", HTTPClient: srv.Client(),
	}, "Name the meaning.")
	if err != nil {
		t.Fatalf("AskText failed: %v", err)
	}
	if res.AnsweredBy != "model-a" || res.Text != `{"concept":"norm"}` {
		t.Fatalf("unexpected result: %+v", res)
	}
	if got.Model != "model-a" || got.MaxTokens != defaultMaxTokens || got.ReasoningEffort != "high" {
		t.Errorf("request parameters: %+v", got)
	}
	if len(got.Messages) != 1 || got.Messages[0].Role != "user" || len(got.Messages[0].Content) != 1 {
		t.Fatalf("messages: %+v", got.Messages)
	}
	part := got.Messages[0].Content[0]
	if part.Type != "text" || part.Text != "Name the meaning." || part.ImageURL != nil {
		t.Errorf("content part: %+v", part)
	}
}

// TestAskTextFallsBackToLaterModel checks retries of the first model and fallback to the second.
func TestAskTextFallsBackToLaterModel(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls <= firstModelAttempts {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		var req askRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.Model != "model-b" {
			t.Errorf("fallback model = %q", req.Model)
		}
		writeAnswer(w, `{"ok":true}`)
	}))
	defer srv.Close()
	res, err := AskText(DescribeConfig{
		Endpoint: srv.URL, Key: "k", Models: []string{"model-a", "model-b"},
		FirstEffort: "high", HTTPClient: srv.Client(),
	}, "Question.")
	if err != nil {
		t.Fatalf("AskText failed: %v", err)
	}
	if res.AnsweredBy != "model-b" || len(res.AttemptErrors) != firstModelAttempts {
		t.Fatalf("unexpected result: %+v", res)
	}
}

// TestAskTextReportsNoModelAnswered checks the shared failure wording when every attempt fails.
func TestAskTextReportsNoModelAnswered(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer srv.Close()
	_, err := AskText(DescribeConfig{
		Endpoint: srv.URL, Key: "k", Models: []string{"model-a"}, FirstEffort: "high", HTTPClient: srv.Client(),
	}, "Question.")
	if err == nil || !strings.Contains(err.Error(), "no model answered") {
		t.Fatalf("error = %v", err)
	}
}
