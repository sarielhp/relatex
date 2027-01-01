package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/authordir"
	"github.com/sarielhp/relatex/internal/bundle"
	"github.com/sarielhp/relatex/internal/figdesc"
	"github.com/sarielhp/relatex/internal/mathdraft"
	"github.com/sarielhp/relatex/internal/mathexport"
	"github.com/sarielhp/relatex/internal/meaningfile"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// mathFormula is one formula of a test document: its MathML and verified TeX.
type mathFormula struct{ mathml, tex string }

var (
	transposeY = mathFormula{`<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mi>Y</mi><mi>T</mi></msup></math>`, "Y^T"}
	transposeX = mathFormula{`<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mi>X</mi><mi>T</mi></msup></math>`, "X^T"}
)

// mathFakeModel is an OpenAI-compatible test server that counts and records requests.
type mathFakeModel struct {
	calls        int
	models, auth []string
	prompts      []string
	server       *httptest.Server
}

// newMathFakeModel starts a fake endpoint answering each request with answer(prompt).
func newMathFakeModel(t *testing.T, answer func(prompt string) string) *mathFakeModel {
	t.Helper()
	fake := &mathFakeModel{}
	fake.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fake.calls++
		fake.auth = append(fake.auth, r.Header.Get("Authorization"))
		var body struct {
			Model    string `json:"model"`
			Messages []struct {
				Content []struct {
					Type string `json:"type"`
					Text string `json:"text"`
				} `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode request: %v", err)
		}
		fake.models = append(fake.models, body.Model)
		prompt := ""
		if len(body.Messages) > 0 && len(body.Messages[0].Content) > 0 {
			prompt = body.Messages[0].Content[0].Text
		}
		fake.prompts = append(fake.prompts, prompt)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"finish_reason": "stop", "message": map[string]any{"content": answer(prompt)}}},
		})
	}))
	t.Cleanup(fake.server.Close)
	return fake
}

// mathJSON builds one strict model answer object.
func mathJSON(node, concept string, args []string, confidence, evidence string) string {
	data, _ := json.Marshal(map[string]any{"node": node, "suggestions": []map[string]any{
		{"concept": concept, "args": args, "confidence": confidence, "evidence": evidence}}})
	return string(data)
}

// mathNodeID is a valid paper document node ID for a small test fixture.
func mathNodeID(number int) string { return fmt.Sprintf("n-%064d", number) }

// mathDocumentFixture builds a valid paper document with one paragraph per formula.
func mathDocumentFixture(t *testing.T, formulas ...mathFormula) map[string]any {
	t.Helper()
	root := mathNodeID(0)
	nodes := map[string]any{root: map[string]any{
		"id": root, "type": "document", "children": []any{},
		"provenance": map[string]any{"inspection_key": "root", "source_hint": "unavailable"},
	}}
	blocks, children := []any{}, []any{}
	for index, formula := range formulas {
		paraID, mathID := mathNodeID(1+index*2), mathNodeID(2+index*2)
		blocks = append(blocks, paraID)
		children = append(children, paraID)
		nodes[paraID] = map[string]any{
			"id": paraID, "type": "paragraph", "children": []any{mathID},
			"provenance": map[string]any{"inspection_key": fmt.Sprintf("block:%d", index), "source_hint": "unavailable"},
			"content": []any{
				map[string]any{"type": "text", "text": "The matrix "},
				map[string]any{"type": "math", "node": mathID},
				map[string]any{"type": "text", "text": " is symmetric."},
			},
		}
		nodes[mathID] = map[string]any{
			"id": mathID, "type": "math", "children": []any{},
			"provenance": map[string]any{"inspection_key": fmt.Sprintf("formula:%d", index), "source_hint": "unavailable"},
			"mathml":     formula.mathml,
			"tex":        map[string]any{"status": "verified", "text": formula.tex},
		}
	}
	nodes[root].(map[string]any)["children"] = children
	return map[string]any{
		"schema_version": "paper-0.1", "profile": "paper-reading-diagnostic-v1", "status": "diagnostic", "qualified": false,
		"identity": map[string]any{"id": "fixture", "input_sha256": strings.Repeat("a", 64)},
		"metadata": map[string]any{"status": "unavailable"},
		"root":     root, "nodes": nodes, "labels": map[string]any{}, "assets": map[string]any{"status": "unverified"},
		"block_order": blocks, "main_block_order": blocks, "note_order": []any{},
		"unverified_requirements": paperdoc.Gaps,
	}
}

// writeMathProduct writes a product directory with the last conversion's document.
func writeMathProduct(t *testing.T, formulas ...mathFormula) (paper, product string) {
	t.Helper()
	paper, product = t.TempDir(), t.TempDir()
	bundle.Write(repositoryRoot(t), filepath.Join(product, "document.json.gz"),
		map[string]any{"document": mathDocumentFixture(t, formulas...), "source_map": map[string]any{"source_files": map[string]any{"main.tex": texDigest(t, paper, "A paper.\n")}}})
	return paper, product
}

// texDigest writes a paper's main file and gives its digest, as a conversion records it.
func texDigest(t *testing.T, paper, text string) string {
	t.Helper()
	if err := os.WriteFile(filepath.Join(paper, "main.tex"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// quietMessages keeps warnings out of the test output.
func quietMessages(t *testing.T) {
	t.Helper()
	previous := messages
	messages = io.Discard
	t.Cleanup(func() { messages = previous })
}

// clearMathDescribeEnv removes the describer's environment variables for one test.
func clearMathDescribeEnv(t *testing.T) {
	t.Helper()
	for _, name := range []string{"RELATEX_DESCRIBER_ENDPOINT", "DESCRIBE_FIGURE_URL", "RELATEX_DESCRIBER_MODELS",
		"DESCRIBE_FIGURE_MODEL", "RELATEX_DESCRIBER_KEY_FILE", "LITELLM_KEY", "DESCRIBE_FIGURE_FIRST_EFFORT"} {
		t.Setenv(name, "")
	}
}

// setMathGlobalConfig writes a global configuration under a temporary XDG_CONFIG_HOME.
func setMathGlobalConfig(t *testing.T, text string) {
	t.Helper()
	base := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", base)
	if err := os.MkdirAll(filepath.Join(base, "relatex"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "relatex", "config.jsonc"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// mathDraftEnv sets up one clean math draft test environment and returns its paper and product.
func mathDraftEnv(t *testing.T, config string, formulas ...mathFormula) (paper, product string) {
	t.Helper()
	quietMessages(t)
	clearMathDescribeEnv(t)
	t.Setenv("LITELLM_KEY", "test-key")
	setMathGlobalConfig(t, config)
	return writeMathProduct(t, formulas...)
}

// recordMathApproval writes a recorded upload approval into the paper's figure sidecar.
func recordMathApproval(t *testing.T, paper string) {
	t.Helper()
	sidecar, err := figdesc.Read(filepath.Join(paper, figdesc.FileName))
	if err != nil {
		t.Fatal(err)
	}
	if err := sidecar.RecordMathApproval(figdesc.Approval{Upload: true, Approved: "2026-12-20", Command: "math draft"}); err != nil {
		t.Fatal(err)
	}
	if err := sidecar.Write(); err != nil {
		t.Fatal(err)
	}
}

// mathEndpointConfig is the global config pointing math_meanings at endpoint.
func mathEndpointConfig(endpoint string) string {
	return fmt.Sprintf(`{"math_meanings": {"endpoint": %q}}`, endpoint)
}

// TestMathDraftWritesValidatedHighAnswer checks one high-confidence answer becomes a drafted entry.
func TestMathDraftWritesValidatedHighAnswer(t *testing.T) {
	fake := newMathFakeModel(t, func(string) string {
		return mathJSON("0", "transpose", []string{"0"}, "high", "The matrix")
	})
	paper, product := mathDraftEnv(t, mathEndpointConfig(fake.server.URL), transposeY)
	recordMathApproval(t, paper)
	report := commandResult("math", "draft", paper, "--output", product)
	path := filepath.Join(paper, authordir.MathMeanings)
	if fake.calls != 1 || len(fake.models) != 1 || fake.models[0] != defaultMathModel {
		t.Fatalf("calls %d models %v", fake.calls, fake.models)
	}
	if report.Get("status") != "success" || report.Get("asked") != int64(1) || report.Get("drafted") != int64(1) ||
		report.Get("skipped") != int64(0) || report.Get("dry_run") != false || report.Get("sidecar") != path {
		t.Fatalf("report %v", ojson.Plain(report))
	}
	if dropped, ok := report.Get("dropped").(ojson.Object); !ok || len(dropped) != 0 {
		t.Errorf("dropped = %v", report.Get("dropped"))
	}
	if failed, ok := report.Get("failed").([]any); !ok || len(failed) != 0 {
		t.Errorf("failed = %v", report.Get("failed"))
	}
	if next := toString(report.Get("next")); !strings.Contains(next, "relatex/math-meanings.toml") {
		t.Errorf("next = %q", next)
	}
	entries, err := meaningfile.Read(path)
	if err != nil || len(entries) != 1 {
		t.Fatalf("entries %v err %v", entries, err)
	}
	want := meaningfile.Entry{
		Formula: mathexport.MeaningHash(mathexport.ParsePaper(transposeY.mathml)), Node: "0", Concept: "transpose",
		Args: "0", Confidence: "high", Status: meaningfile.StatusDrafted, Evidence: "The matrix",
		Model: defaultMathModel, Prompt: mathdraft.PromptVersion, Drafted: today(), TeX: "Y^T", Rank: "1",
	}
	if entries[0] != want {
		t.Errorf("entry %+v, want %+v", entries[0], want)
	}
}

// TestMathDraftDropsAnswers checks rejected answers write nothing and are counted by reason.
func TestMathDraftDropsAnswers(t *testing.T) {
	cases := []struct {
		name, concept, confidence, evidence, reason string
		args                                        []string
	}{
		{"medium confidence", "transpose", "medium", "The matrix", "medium-confidence", []string{"0"}},
		{"low confidence", "transpose", "low", "The matrix", "low-confidence", []string{"0"}},
		{"unknown concept", "bogus", "high", "The matrix", "unknown-concept", []string{"0"}},
		{"wrong arity", "transpose", "high", "The matrix", "arity", []string{}},
		{"evidence absent", "transpose", "high", "never shown", "evidence", []string{"0"}},
		{"evidence short", "transpose", "high", "a", "evidence", []string{"0"}},
		{"evidence punctuation", "transpose", "high", "$", "evidence", []string{"0"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := newMathFakeModel(t, func(string) string {
				return mathJSON("0", tc.concept, tc.args, tc.confidence, tc.evidence)
			})
			paper, product := mathDraftEnv(t, mathEndpointConfig(fake.server.URL), transposeY)
			recordMathApproval(t, paper)
			report := commandResult("math", "draft", paper, "--output", product)
			path := filepath.Join(paper, authordir.MathMeanings)
			if fake.calls != 1 || report.Get("status") != "success" || report.Get("drafted") != int64(0) {
				t.Fatalf("calls %d report %v", fake.calls, ojson.Plain(report))
			}
			dropped, ok := report.Get("dropped").(ojson.Object)
			if !ok || dropped.Get(tc.reason) != int64(1) {
				t.Errorf("dropped = %v, want %s once", report.Get("dropped"), tc.reason)
			}
			if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("a dropped answer wrote %s: %v", path, err)
			}
		})
	}
}

// TestMathDraftKeepsConfirmedEntryAndAddsAnotherFormula checks a decided entry survives a run.
func TestMathDraftKeepsConfirmedEntryAndAddsAnotherFormula(t *testing.T) {
	fake := newMathFakeModel(t, func(prompt string) string {
		if strings.Contains(prompt, "FORMULA TeX:\nX^T") {
			return mathJSON("0", "transpose", []string{"0"}, "high", "The matrix")
		}
		return mathJSON("0", "transpose", []string{"0"}, "high", "The matrix")
	})
	paper, product := mathDraftEnv(t, mathEndpointConfig(fake.server.URL), transposeY, transposeX)
	path := filepath.Join(paper, authordir.MathMeanings)
	hashY := mathexport.MeaningHash(mathexport.ParsePaper(transposeY.mathml))
	hashX := mathexport.MeaningHash(mathexport.ParsePaper(transposeX.mathml))
	confirmed := meaningfile.Entry{
		Formula: hashY, Node: "0", Concept: "transpose", Args: "0", Confidence: "high",
		Status: meaningfile.StatusConfirmed, Evidence: "author decision", Model: "author-model",
		Prompt: "math-draft-1", Drafted: "2026-12-01", TeX: "Y^T",
	}
	if err := meaningfile.Write(path, []meaningfile.Entry{confirmed}); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	blocks := strings.Split(strings.TrimSpace(string(before)), "\n\n")
	if len(blocks) != 2 {
		t.Fatalf("unexpected sidecar blocks: %q", before)
	}
	recordMathApproval(t, paper)
	report := commandResult("math", "draft", paper, "--output", product)
	if fake.calls != 1 || report.Get("skipped") != int64(1) || report.Get("asked") != int64(1) || report.Get("drafted") != int64(1) {
		t.Fatalf("calls %d report %v", fake.calls, ojson.Plain(report))
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(after), blocks[1]) {
		t.Errorf("confirmed entry block changed:\nbefore:\n%s\nafter:\n%s", blocks[1], after)
	}
	entries, err := meaningfile.Read(path)
	if err != nil || len(entries) != 2 {
		t.Fatalf("entries %v err %v", entries, err)
	}
	kept, added := false, false
	for _, entry := range entries {
		if entry.Formula == hashY {
			kept = entry == confirmed
		}
		if entry.Formula == hashX {
			added = entry.Status == meaningfile.StatusDrafted && entry.Concept == "transpose" && entry.Node == "0"
		}
	}
	if !kept || !added {
		t.Errorf("kept %v added %v entries %+v", kept, added, entries)
	}
}

// TestMathDraftDryRunListsEntriesWithoutWriting checks dry-run asks but writes nothing.
func TestMathDraftDryRunListsEntriesWithoutWriting(t *testing.T) {
	fake := newMathFakeModel(t, func(string) string {
		return mathJSON("0", "transpose", []string{"0"}, "high", "The matrix")
	})
	paper, product := mathDraftEnv(t, mathEndpointConfig(fake.server.URL), transposeY)
	recordMathApproval(t, paper)
	report := commandResult("math", "draft", paper, "--output", product, "--dry-run")
	path := filepath.Join(paper, authordir.MathMeanings)
	if fake.calls != 1 || report.Get("dry_run") != true || report.Get("drafted") != int64(1) {
		t.Fatalf("calls %d report %v", fake.calls, ojson.Plain(report))
	}
	if report.Get("next") != nil {
		t.Errorf("dry run offered next: %v", report.Get("next"))
	}
	listed, ok := report.Get("entries").([]any)
	if !ok || len(listed) != 1 {
		t.Fatalf("entries = %v", report.Get("entries"))
	}
	entry, ok := listed[0].(ojson.Object)
	if !ok || entry.Get("node") != "0" || entry.Get("concept") != "transpose" || entry.Get("args") != "0" ||
		entry.Get("evidence") != "The matrix" || entry.Get("tex") != "Y^T" {
		t.Errorf("entry = %v", listed[0])
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("dry run wrote %s: %v", path, err)
	}
}

// TestMathDraftNeedsEndpointAndKey checks missing service settings fail before any call.
func TestMathDraftNeedsEndpointAndKey(t *testing.T) {
	t.Run("no endpoint", func(t *testing.T) {
		quietMessages(t)
		clearMathDescribeEnv(t)
		t.Setenv("LITELLM_KEY", "fake")
		setMathGlobalConfig(t, `{}`)
		paper, product := writeMathProduct(t, transposeY)
		got := failure(func() { commandResult("math", "draft", paper, "--output", product) })
		for _, want := range []string{"math_meanings.endpoint", "alt_text.endpoint", "math_meanings.key_file", "LITELLM_KEY"} {
			if !strings.Contains(got, want) {
				t.Errorf("failure %q lacks %q", got, want)
			}
		}
	})
	t.Run("no key", func(t *testing.T) {
		quietMessages(t)
		clearMathDescribeEnv(t)
		setMathGlobalConfig(t, `{"math_meanings": {"endpoint": "http://127.0.0.1:1"}}`)
		paper, product := writeMathProduct(t, transposeY)
		got := failure(func() { commandResult("math", "draft", paper, "--output", product) })
		for _, want := range []string{"math_meanings.key_file", "alt_text.key_file", "math_meanings.endpoint"} {
			if !strings.Contains(got, want) {
				t.Errorf("failure %q lacks %q", got, want)
			}
		}
	})
}

// TestMathDraftRequiresAndRecordsUploadApproval checks approval refusal and recording.
func TestMathDraftRequiresAndRecordsUploadApproval(t *testing.T) {
	t.Run("without approval sends nothing", func(t *testing.T) {
		fake := newMathFakeModel(t, func(string) string {
			return mathJSON("0", "transpose", []string{"0"}, "high", "The matrix")
		})
		paper, product := mathDraftEnv(t, mathEndpointConfig(fake.server.URL), transposeY)
		got := failure(func() { commandResult("math", "draft", paper, "--output", product) })
		if !strings.Contains(got, "math draft") || !strings.Contains(got, "--allow-upload") || !strings.Contains(got, figdesc.FileName) {
			t.Errorf("refusal %q", got)
		}
		if fake.calls != 0 {
			t.Errorf("asked the model %d times without approval", fake.calls)
		}
		for _, path := range []string{filepath.Join(paper, authordir.MathMeanings), filepath.Join(paper, figdesc.FileName)} {
			if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("refusal wrote %s: %v", path, err)
			}
		}
	})
	t.Run("figure approval does not authorize math", func(t *testing.T) {
		fake := newMathFakeModel(t, func(string) string {
			return mathJSON("0", "transpose", []string{"0"}, "high", "The matrix")
		})
		paper, product := mathDraftEnv(t, mathEndpointConfig(fake.server.URL), transposeY)
		sidecar, err := figdesc.Read(filepath.Join(paper, figdesc.FileName))
		if err != nil {
			t.Fatal(err)
		}
		if err := sidecar.RecordApproval(figdesc.Approval{Upload: true, Approved: "2026-12-20", Command: "describe"}); err != nil {
			t.Fatal(err)
		}
		if err := sidecar.Write(); err != nil {
			t.Fatal(err)
		}
		got := failure(func() { commandResult("math", "draft", paper, "--output", product) })
		if !strings.Contains(got, "math draft") || !strings.Contains(got, "--allow-upload") || fake.calls != 0 {
			t.Errorf("refusal %q calls %d", got, fake.calls)
		}
		if _, err := os.Stat(filepath.Join(paper, authordir.MathMeanings)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("refusal wrote math sidecar: %v", err)
		}
	})
	t.Run("alt_text uploads false still needs approval", func(t *testing.T) {
		fake := newMathFakeModel(t, func(string) string {
			return mathJSON("0", "transpose", []string{"0"}, "high", "The matrix")
		})
		config := fmt.Sprintf(`{"alt_text": {"uploads": false}, "math_meanings": {"endpoint": %q}}`, fake.server.URL)
		paper, product := mathDraftEnv(t, config, transposeY)
		got := failure(func() { commandResult("math", "draft", paper, "--output", product) })
		if !strings.Contains(got, "--allow-upload") || fake.calls != 0 {
			t.Errorf("refusal %q calls %d", got, fake.calls)
		}
	})
	t.Run("allow upload records and drafts", func(t *testing.T) {
		fake := newMathFakeModel(t, func(string) string {
			return mathJSON("0", "transpose", []string{"0"}, "high", "The matrix")
		})
		paper, product := mathDraftEnv(t, mathEndpointConfig(fake.server.URL), transposeY)
		quietMessages(t)
		status, _, stderr := run(t, "math", "draft", paper, "--output", product, "--allow-upload")
		if status != 0 {
			t.Fatalf("status %d stderr %q", status, stderr)
		}
		if host := strings.TrimPrefix(fake.server.URL, "http://"); !strings.Contains(stderr, "Sending formula") || !strings.Contains(stderr, host) {
			t.Errorf("upload note %q lacks the endpoint host %q", stderr, host)
		}
		if fake.calls != 1 {
			t.Errorf("calls %d", fake.calls)
		}
		sidecar, err := figdesc.Read(filepath.Join(paper, figdesc.FileName))
		if err != nil || !sidecar.MathApproval.Upload || sidecar.MathApproval.Command != "math draft" ||
			sidecar.MathApproval.Approved != today() || sidecar.Approval.Upload {
			t.Errorf("approval %+v err %v", sidecar.MathApproval, err)
		}
		if entries, err := meaningfile.Read(filepath.Join(paper, authordir.MathMeanings)); err != nil || len(entries) != 1 {
			t.Errorf("entries %v err %v", entries, err)
		}
	})
	t.Run("recorded approval drafts without flag", func(t *testing.T) {
		fake := newMathFakeModel(t, func(string) string {
			return mathJSON("0", "transpose", []string{"0"}, "high", "The matrix")
		})
		paper, product := mathDraftEnv(t, mathEndpointConfig(fake.server.URL), transposeY)
		recordMathApproval(t, paper)
		report := commandResult("math", "draft", paper, "--output", product)
		if fake.calls != 1 || report.Get("drafted") != int64(1) {
			t.Fatalf("calls %d report %v", fake.calls, ojson.Plain(report))
		}
	})
	t.Run("dry run with allow-upload records nothing", func(t *testing.T) {
		fake := newMathFakeModel(t, func(string) string {
			return mathJSON("0", "transpose", []string{"0"}, "high", "The matrix")
		})
		paper, product := mathDraftEnv(t, mathEndpointConfig(fake.server.URL), transposeY)
		quietMessages(t)
		status, _, stderr := run(t, "math", "draft", paper, "--output", product, "--dry-run", "--allow-upload")
		if status != 0 {
			t.Fatalf("status %d stderr %q", status, stderr)
		}
		if fake.calls != 1 {
			t.Errorf("dry run calls %d", fake.calls)
		}
		for _, path := range []string{filepath.Join(paper, authordir.MathMeanings), filepath.Join(paper, figdesc.FileName)} {
			if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("dry run with --allow-upload wrote %s: %v", path, err)
			}
		}
	})
	t.Run("dry run without approval sends nothing", func(t *testing.T) {
		fake := newMathFakeModel(t, func(string) string {
			return mathJSON("0", "transpose", []string{"0"}, "high", "The matrix")
		})
		paper, product := mathDraftEnv(t, mathEndpointConfig(fake.server.URL), transposeY)
		got := failure(func() { commandResult("math", "draft", paper, "--output", product, "--dry-run") })
		if !strings.Contains(got, "--allow-upload") || fake.calls != 0 {
			t.Errorf("refusal %q calls %d", got, fake.calls)
		}
	})
}

// TestMathMeaningsSettings checks fallback, own keys, defaults, validation and project refusal.
func TestMathMeaningsSettings(t *testing.T) {
	t.Run("falls back to alt_text and the math default model", func(t *testing.T) {
		text := `{"alt_text": {"endpoint": "http://alt/v1", "models": ["vision-a"], "key_file": "~/.config/auth/key"}, "math_meanings": {}}`
		settings := mathMeaningsSettings(mergeSettings(configDefaults(), readConfig(writeConfig(t, text))))
		home, _ := os.UserHomeDir()
		if settings.endpoint != "http://alt/v1" || len(settings.models) != 1 || settings.models[0] != "vision-a" ||
			settings.keyFile != filepath.Join(home, ".config/auth/key") || settings.sectionName() != "math_meanings" {
			t.Errorf("fallback settings %+v", settings)
		}
		defaults := mathMeaningsSettings(configDefaults())
		if defaults.endpoint != "" || len(defaults.models) != 1 || defaults.models[0] != defaultMathModel || defaults.keyFile != "" {
			t.Errorf("default settings %+v", defaults)
		}
	})
	t.Run("own keys win", func(t *testing.T) {
		text := `{"alt_text": {"endpoint": "http://alt/v1", "models": ["vision"], "key_file": "/alt/key"}, ` +
			`"math_meanings": {"endpoint": "https://math/v1", "models": ["math-a", "math-b"], "key_file": "/math/key"}}`
		settings := mathMeaningsSettings(mergeSettings(configDefaults(), readConfig(writeConfig(t, text))))
		if settings.endpoint != "https://math/v1" || len(settings.models) != 2 || settings.models[0] != "math-a" ||
			settings.models[1] != "math-b" || settings.keyFile != "/math/key" {
			t.Errorf("own settings %+v", settings)
		}
	})
	t.Run("key file error names math_meanings", func(t *testing.T) {
		text := `{"math_meanings": {"key_file": "/definitely/missing/math-key"}}`
		settings := mathMeaningsSettings(mergeSettings(configDefaults(), readConfig(writeConfig(t, text))))
		got := failure(settings.checkKeyFile)
		if !strings.Contains(got, "math_meanings.key_file") || strings.Contains(got, "alt_text.key_file") {
			t.Errorf("key file failure %q", got)
		}
	})
	t.Run("validation", func(t *testing.T) {
		cases := map[string]string{
			`{"math_meanings": {}}`: "",
			`{"math_meanings": {"endpoint": "http://h/v1", "models": ["m"], "key_file": "~/k"}}`: "",
			`{"math_meanings": []}`:                        `"math_meanings" must be an object`,
			`{"math_meanings": {"endpoint": "tqed:4000"}}`: `"math_meanings.endpoint" must be an http`,
			`{"math_meanings": {"endpoint": null}}`:        `"math_meanings.endpoint" must be an http`,
			`{"math_meanings": {"models": []}}`:            `"math_meanings.models" must be a non-empty list`,
			`{"math_meanings": {"models": null}}`:          `"math_meanings.models" must be a non-empty list`,
			`{"math_meanings": {"key_file": ""}}`:          `"math_meanings.key_file" must be a file name`,
			`{"math_meanings": {"key_file": null}}`:        `"math_meanings.key_file" must be a file name`,
			`{"math_meanings": {"timeout_seconds": 30}}`:   `unknown setting "math_meanings.timeout_seconds"`,
		}
		for text, want := range cases {
			got := failure(func() { readConfig(writeConfig(t, text)) })
			if want == "" && got != "" || want != "" && !strings.Contains(got, want) {
				t.Errorf("%s: got %q, want %q", text, got, want)
			}
		}
	})
	t.Run("paper may not set math_meanings", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		paper := t.TempDir()
		path := filepath.Join(paper, projectConfig)
		if err := authordir.Ensure(path); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(`{"math_meanings": {"endpoint": "http://x/v1"}}`), 0o644); err != nil {
			t.Fatal(err)
		}
		got := failure(func() { loadConfig(paper) })
		if !strings.Contains(got, `"math_meanings" may be set only in the global configuration`) {
			t.Errorf("project math_meanings was accepted: %q", got)
		}
		template := projectTemplate()
		if strings.Contains(template, "math_meanings") || strings.Contains(template, "Math meanings") {
			t.Error("the project template offers math_meanings")
		}
		if !strings.Contains(configTemplate, `"math_meanings": {}`) || !strings.Contains(configTemplate, "// Math meanings") {
			t.Error("the global template lacks math_meanings")
		}
	})
}

// TestMathDraftUsesAltTextFallbackAndModelOverride checks the end-to-end fallback service settings.
func TestMathDraftUsesAltTextFallbackAndModelOverride(t *testing.T) {
	fake := newMathFakeModel(t, func(string) string {
		return mathJSON("0", "transpose", []string{"0"}, "high", "The matrix")
	})
	key := filepath.Join(t.TempDir(), "key")
	if err := os.WriteFile(key, []byte("secret-key"), 0o600); err != nil {
		t.Fatal(err)
	}
	config := fmt.Sprintf(`{"alt_text": {"endpoint": %q, "key_file": %q}, "math_meanings": {}}`,
		fake.server.URL, key)
	paper, product := mathDraftEnv(t, config, transposeY)
	// mathDraftEnv sets LITELLM_KEY; clear it so the key must come from alt_text.key_file.
	t.Setenv("LITELLM_KEY", "")
	recordMathApproval(t, paper)
	report := commandResult("math", "draft", paper, "--output", product, "--model", "custom/math-model")
	if fake.calls != 1 || len(fake.auth) != 1 || fake.auth[0] != "Bearer secret-key" || len(fake.models) != 1 ||
		fake.models[0] != "custom/math-model" {
		t.Fatalf("calls %d auth %v models %v", fake.calls, fake.auth, fake.models)
	}
	if report.Get("drafted") != int64(1) {
		t.Fatalf("report %v", ojson.Plain(report))
	}
	entries, err := meaningfile.Read(filepath.Join(paper, authordir.MathMeanings))
	if err != nil || len(entries) != 1 || entries[0].Model != "custom/math-model" {
		t.Fatalf("entries %+v err %v", entries, err)
	}
}
