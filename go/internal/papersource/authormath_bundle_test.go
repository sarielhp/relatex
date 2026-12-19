package papersource

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/diagnostics"
	"github.com/sarielhp/relatex/internal/notes"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

func testDiagnostics(t *testing.T, root string) *diagnostics.Diagnostics {
	t.Helper()
	diags, err := newStageDiagnostics(root)
	if err != nil {
		t.Fatal(err)
	}
	return diags
}

func testMathDocument() (*paperdoc.Document, string, string) {
	mml1 := `<math xmlns="http://www.w3.org/1998/Math/MathML"><msub><mi>x</mi><mi>i</mi></msub><mo>+</mo><mn>1</mn></math>`
	mml2 := `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>y</mi></math>`
	doc := &paperdoc.Document{Nodes: map[string]*paperdoc.Node{
		"m1": {ID: "m1", Type: "math", MathML: &mml1, Provenance: paperdoc.Provenance{InspectionKey: "occ-1"}},
		"m2": {ID: "m2", Type: "math", MathML: &mml2, Provenance: paperdoc.Provenance{InspectionKey: "occ-2"}},
		"p1": {ID: "p1", Type: "paragraph"},
	}}
	return doc, mml1, mml2
}

func writeMathVerification(t *testing.T, dir string, data []byte) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, MathVerificationFile), data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestMissingMathVerificationWithoutEngineRefuses(t *testing.T) {
	source, _ := pageCountSource(t)
	source.engine = ""
	doc, _, _ := testMathDocument()
	if err := source.authorMathSource(inspectionRecord{}, doc); !errors.Is(err, ErrMissingMathVerification) {
		t.Fatalf("authorMathSource = %v, want ErrMissingMathVerification", err)
	}
	if err := source.formulaTeX(doc); !errors.Is(err, ErrMissingMathVerification) {
		t.Fatalf("formulaTeX = %v, want ErrMissingMathVerification", err)
	}
	// New must not silently replace an explicit empty Engine with DefaultEngine().
	reopened, err := New(source.Root, source.directory, Options{Areas: reading.Areas{Notes: notes.NewTyped}}, testDiagnostics(t, source.Root))
	if err != nil {
		t.Fatal(err)
	}
	if reopened.engine != "" {
		t.Fatalf("New with empty Engine set engine=%q, want empty", reopened.engine)
	}
}

func TestPrecomputeMathVerificationRequiresEngine(t *testing.T) {
	source, _ := pageCountSource(t)
	err := PrecomputeMathVerification(PrecomputeOptions{Root: source.Root, ProbeDir: source.directory})
	if !errors.Is(err, ErrMissingMathVerification) {
		t.Fatalf("PrecomputeMathVerification(Engine=\"\") = %v, want ErrMissingMathVerification", err)
	}
}

func TestPrecomputedMathRoundTripAppliesWithoutEngine(t *testing.T) {
	source, _ := pageCountSource(t)
	source.engine = ""
	doc, mml1, mml2 := testMathDocument()
	pm := &PrecomputedMath{
		SchemaVersion: MathVerificationSchema,
		AuthorMath:    true,
		Author: &PrecomputedAuthorMath{
			Macros:   map[string]any{"foo": map[string]any{"parameters": int64(1), "body": "#1+1"}},
			Packages: []string{"bm", "mathrsfs"},
			Nodes: map[string]PrecomputedAuthorNode{
				"m1": {
					InspectionKey: "occ-1",
					MathMLSHA256:  digest([]byte(mml1)),
					TeX:           map[string]any{"status": "verified", "text": "x_i+1", "form": "inline", "row": int64(1)},
				},
				"m2": {
					InspectionKey: "occ-2",
					MathMLSHA256:  digest([]byte(mml2)),
					TeX:           map[string]any{"status": "unverified", "reason": "math.source_differs", "text": "y", "form": "inline"},
				},
			},
			Reasons: []AuthorMathReason{{Reason: "math.source_differs", Count: 1}},
		},
		FormulaTeX: PrecomputedFormulaTeX{
			Formulas: 2,
			Verified: 1,
			TopClass: "not typeset",
			Nodes: map[string]PrecomputedFormulaNode{
				"m1": {MathMLSHA256: digest([]byte(mml1)), TeX: map[string]any{"text": "x_i+1"}},
				"m2": {MathMLSHA256: digest([]byte(mml2))},
			},
		},
	}
	encoded1, err := canonjson.Marshal(encodePrecomputedMath(pm))
	if err != nil {
		t.Fatal(err)
	}
	encoded2, err := canonjson.Marshal(encodePrecomputedMath(pm))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(encoded1, encoded2) {
		t.Fatal("encoded math-verification.json is not deterministic")
	}
	writeMathVerification(t, source.directory, encoded1)
	if err := source.authorMathSource(inspectionRecord{}, doc); err != nil {
		t.Fatalf("authorMathSource: %v", err)
	}
	if err := source.formulaTeX(doc); err != nil {
		t.Fatalf("formulaTeX: %v", err)
	}
	macros, _ := doc.Extra["math_macros"].(map[string]any)
	foo, _ := macros["foo"].(map[string]any)
	if foo["parameters"] != int64(1) {
		t.Fatalf("math_macros.foo.parameters = %T(%v), want int64(1)", foo["parameters"], foo["parameters"])
	}
	if !reflect.DeepEqual(doc.Extra["math_packages"], []any{"bm", "mathrsfs"}) {
		t.Fatalf("math_packages = %#v", doc.Extra["math_packages"])
	}
	if doc.Nodes["m1"].Tex["row"] != int64(1) {
		t.Fatalf("m1.Tex.row = %T(%v), want int64(1)", doc.Nodes["m1"].Tex["row"], doc.Nodes["m1"].Tex["row"])
	}
	if got := doc.Nodes["m1"].FormulaTeX["text"]; got != "x_i+1" {
		t.Fatalf("m1.FormulaTeX.text = %q, want x_i+1", got)
	}
	if doc.Nodes["m2"].FormulaTeX != nil {
		t.Fatalf("m2.FormulaTeX = %#v, want nil", doc.Nodes["m2"].FormulaTeX)
	}
	entries := source.diagnostics.Entries()
	if len(entries) != 2 {
		t.Fatalf("diagnostics = %#v, want 2 entries", entries)
	}
	first, _ := entries[0].(map[string]any)
	second, _ := entries[1].(map[string]any)
	if first["code"] != "math.source_differs" || !strings.Contains(fmt.Sprint(first["message"]), "1 formula keep") {
		t.Fatalf("first diagnostic = %#v", first)
	}
	if second["code"] != "math.formula_tex_unverified" || !strings.Contains(fmt.Sprint(second["message"]), "most often: not typeset") {
		t.Fatalf("second diagnostic = %#v", second)
	}
}

func TestInvalidOrMismatchedMathVerificationRefused(t *testing.T) {
	_, mml1, mml2 := testMathDocument()
	valid := fmt.Sprintf(
		`{"schema_version":%q,"author_math":true,"author":{"macros":{},"packages":[],"nodes":{"m1":{"inspection_key":"occ-1","mathml_sha256":%q,"tex":{"status":"verified","text":"x","form":"inline"}},"m2":{"inspection_key":"occ-2","mathml_sha256":%q,"tex":{"status":"verified","text":"y","form":"inline"}}},"reasons":[]},"formula_tex":{"formulas":2,"verified":2,"nodes":{"m1":{"mathml_sha256":%q,"tex":{"text":"x"}},"m2":{"mathml_sha256":%q,"tex":{"text":"y"}}}}}`,
		MathVerificationSchema, digest([]byte(mml1)), digest([]byte(mml2)), digest([]byte(mml1)), digest([]byte(mml2)),
	)
	for _, tc := range []struct {
		name    string
		payload string
		run     func(*Source, *paperdoc.Document) error
	}{
		{"corrupt json", `{`, func(s *Source, d *paperdoc.Document) error { return s.formulaTeX(d) }},
		{"trailing json", valid + `{}`, func(s *Source, d *paperdoc.Document) error { return s.formulaTeX(d) }},
		{"wrong schema", `{"schema_version":"relatex.math-verification/v99","author_math":false,"formula_tex":{"formulas":0,"verified":0,"nodes":{}}}`, func(s *Source, d *paperdoc.Document) error { return s.formulaTeX(d) }},
		{"author payload when false", `{"schema_version":"relatex.math-verification/v1","author_math":false,"author":{},"formula_tex":{"formulas":0,"verified":0,"nodes":{}}}`, func(s *Source, d *paperdoc.Document) error { return s.formulaTeX(d) }},
		{"missing top_class", fmt.Sprintf(`{"schema_version":%q,"author_math":false,"formula_tex":{"formulas":1,"verified":0,"nodes":{"m1":{"mathml_sha256":%q}}}}`, MathVerificationSchema, digest([]byte(mml1))), func(s *Source, d *paperdoc.Document) error { return s.formulaTeX(d) }},
		{"formula count mismatch", fmt.Sprintf(`{"schema_version":%q,"author_math":false,"formula_tex":{"formulas":2,"verified":0,"top_class":"not typeset","nodes":{"m1":{"mathml_sha256":%q}}}}`, MathVerificationSchema, digest([]byte(mml1))), func(s *Source, d *paperdoc.Document) error { return s.formulaTeX(d) }},
		{"author not precomputed", fmt.Sprintf(`{"schema_version":%q,"author_math":false,"formula_tex":{"formulas":2,"verified":2,"nodes":{"m1":{"mathml_sha256":%q,"tex":{"text":"x"}},"m2":{"mathml_sha256":%q,"tex":{"text":"y"}}}}}`, MathVerificationSchema, digest([]byte(mml1)), digest([]byte(mml2))), func(s *Source, d *paperdoc.Document) error { return s.authorMathSource(inspectionRecord{}, d) }},
		{"author key mismatch", strings.Replace(valid, `"occ-1"`, `"wrong-key"`, 1), func(s *Source, d *paperdoc.Document) error { return s.authorMathSource(inspectionRecord{}, d) }},
		{"author mathml mismatch", strings.Replace(valid, digest([]byte(mml1)), digest([]byte("other")), 1), func(s *Source, d *paperdoc.Document) error { return s.authorMathSource(inspectionRecord{}, d) }},
		{"author missing node", strings.Replace(valid, `,"m2":{"inspection_key":"occ-2","mathml_sha256":"`+digest([]byte(mml2))+`","tex":{"status":"verified","text":"y","form":"inline"}}`, "", 1), func(s *Source, d *paperdoc.Document) error { return s.authorMathSource(inspectionRecord{}, d) }},
		{"author extra node", strings.Replace(valid, `"reasons":[]`, `"reasons":[]`, 1), func(s *Source, d *paperdoc.Document) error {
			delete(d.Nodes, "m2")
			return s.authorMathSource(inspectionRecord{}, d)
		}},
		{"formula mathml mismatch", fmt.Sprintf(`{"schema_version":%q,"author_math":false,"formula_tex":{"formulas":2,"verified":2,"nodes":{"m1":{"mathml_sha256":%q,"tex":{"text":"x"}},"m2":{"mathml_sha256":%q,"tex":{"text":"y"}}}}}`, MathVerificationSchema, digest([]byte("other")), digest([]byte(mml2))), func(s *Source, d *paperdoc.Document) error { return s.formulaTeX(d) }},
		{"formula missing node", fmt.Sprintf(`{"schema_version":%q,"author_math":false,"formula_tex":{"formulas":1,"verified":1,"nodes":{"m1":{"mathml_sha256":%q,"tex":{"text":"x"}}}}}`, MathVerificationSchema, digest([]byte(mml1))), func(s *Source, d *paperdoc.Document) error { return s.formulaTeX(d) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source, _ := pageCountSource(t)
			source.engine = ""
			doc, _, _ := testMathDocument()
			writeMathVerification(t, source.directory, []byte(tc.payload))
			err := tc.run(source, doc)
			if !errors.Is(err, ErrInvalidMathVerification) {
				t.Fatalf("got %v, want ErrInvalidMathVerification", err)
			}
		})
	}
}

func TestMathVerificationSymlinkEscapeRefused(t *testing.T) {
	source, _ := pageCountSource(t)
	source.engine = ""
	outside := filepath.Join(t.TempDir(), MathVerificationFile)
	if err := os.WriteFile(outside, []byte(`{"schema_version":"relatex.math-verification/v1","author_math":false,"formula_tex":{"formulas":0,"verified":0,"nodes":{}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(source.directory, MathVerificationFile)); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	doc, _, _ := testMathDocument()
	if err := source.formulaTeX(doc); !errors.Is(err, ErrInvalidMathVerification) {
		t.Fatalf("symlink escape = %v, want ErrInvalidMathVerification", err)
	}
}

func TestPrecomputeMathVerificationAndReconcileWithoutTeX(t *testing.T) {
	if testing.Short() {
		t.Skip("a real TeX run: skipped under -short")
	}
	engine := command.TeXLiveBin("lualatex")
	if _, err := os.Stat(engine); err != nil {
		t.Skip("LuaLaTeX not available")
	}
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	root, _ := filepath.Abs("../../..")
	source, _ := pageCountSource(t)
	source.Root = root
	source.engine = ""
	liveOut := t.TempDir()
	// Live Reconcile baseline with real LuaLaTeX (no math-verification.json).
	if _, err := Reconcile(root, source.directory, liveOut, Options{AuthorMath: true, Engine: engine, Areas: source.areas}); err != nil {
		t.Fatalf("live Reconcile: %v", err)
	}
	// Precompute math-verification.json using real LuaLaTeX.
	if err := PrecomputeMathVerification(PrecomputeOptions{
		Root:                 root,
		ProbeDir:             source.directory,
		Engine:               engine,
		AuthorMath:           true,
		Areas:                source.areas,
		FormulaTeXProjectDir: t.TempDir(),
	}); err != nil {
		t.Fatalf("PrecomputeMathVerification: %v", err)
	}
	// Reconcile with Engine: "" must succeed with zero TeXLive and produce identical document & diagnostics.
	bundleOut := t.TempDir()
	if _, err := Reconcile(root, source.directory, bundleOut, Options{AuthorMath: true, Engine: "", Areas: source.areas}); err != nil {
		t.Fatalf("bundle Reconcile (Engine=\"\"): %v", err)
	}
	// Verify math-verification.json is valid and author_math is true.
	raw, err := os.ReadFile(filepath.Join(source.directory, MathVerificationFile))
	if err != nil {
		t.Fatal(err)
	}
	pm, err := decodePrecomputedMath(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !pm.AuthorMath || pm.Author == nil {
		t.Fatalf("expected precomputed author math, got %+v", pm)
	}
	for _, name := range []string{"document.json", "diagnostics.json"} {
		liveBytes, err := os.ReadFile(filepath.Join(liveOut, name))
		if err != nil {
			t.Fatal(err)
		}
		bundleBytes, err := os.ReadFile(filepath.Join(bundleOut, name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(liveBytes, bundleBytes) {
			t.Fatalf("%s differs between live and precomputed Reconcile:\nlive:   %s\nbundle: %s", name, liveBytes, bundleBytes)
		}
	}
}

func TestLiveFormulaTeXPrecomputeAndReplayWithoutTeX(t *testing.T) {
	if testing.Short() {
		t.Skip("a real TeX run: skipped under -short")
	}
	engine := command.TeXLiveBin("lualatex")
	if _, err := os.Stat(engine); err != nil {
		t.Skip("LuaLaTeX not available")
	}
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	root, _ := filepath.Abs("../../..")
	mathml := `<math xmlns="http://www.w3.org/1998/Math/MathML"><msub><mi>𝑥</mi><mi>𝑖</mi></msub><mo lspace="0.222em" rspace="0.222em">+</mo><mn>1</mn></math>`
	liveDoc := &paperdoc.Document{Nodes: map[string]*paperdoc.Node{"m": {ID: "m", Type: "math", MathML: &mathml}}}
	dir := t.TempDir()
	precompute := &Source{Root: root, directory: dir, engine: engine, diagnostics: testDiagnostics(t, root)}
	ftex, err := precompute.computePrecomputedFormulaTeX(liveDoc, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if ftex.Formulas != 1 || ftex.Verified != 1 {
		t.Fatalf("precomputed formula_tex = %+v", ftex)
	}
	data, err := canonjson.Marshal(encodePrecomputedMath(&PrecomputedMath{
		SchemaVersion: MathVerificationSchema,
		FormulaTeX:    ftex,
	}))
	if err != nil {
		t.Fatal(err)
	}
	writeMathVerification(t, dir, data)
	replayDoc := &paperdoc.Document{Nodes: map[string]*paperdoc.Node{"m": {ID: "m", Type: "math", MathML: &mathml}}}
	replay := &Source{Root: root, directory: dir, engine: "", diagnostics: testDiagnostics(t, root)}
	if err := replay.formulaTeX(replayDoc); err != nil {
		t.Fatalf("replay formulaTeX (Engine=\"\"): %v", err)
	}
	if !reflect.DeepEqual(liveDoc.Nodes["m"].FormulaTeX, replayDoc.Nodes["m"].FormulaTeX) {
		t.Fatalf("formula_tex mismatch: live=%#v replay=%#v", liveDoc.Nodes["m"].FormulaTeX, replayDoc.Nodes["m"].FormulaTeX)
	}
	if got := replayDoc.Nodes["m"].FormulaTeX["text"]; got != "x_i+1" {
		t.Fatalf("replay formula_tex.text = %q, want x_i+1", got)
	}
}
