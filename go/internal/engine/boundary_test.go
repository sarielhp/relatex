package engine

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/texsandbox"
)

// Compare the bytes the pipeline writes, including canonical float spelling and empty containers.
func assertRecord(t *testing.T, got any, expected string) {
	t.Helper()
	data, err := canonjson.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	want, err := canonjson.Decode(strings.NewReader(expected))
	if err != nil {
		t.Fatal(err)
	}
	golden, err := canonjson.Marshal(want)
	if err != nil || !bytes.Equal(data, golden) {
		t.Fatalf("record\n%s\nwant\n%s (%v)", data, golden, err)
	}
}

func TestProbeReportFromExportedFields(t *testing.T) {
	report := ProbeReport{
		Identity: Identity{"<&", 9007199254740993}, Jobs: 2, Seconds: 1,
		Results: map[string]BuildResult{
			"control": {Compiled: true, Passes: 2, UndefinedReferences: true, Errors: []string{"! first"},
				SettlingErrors: []string{"! settled"}, Stream: "rejected"},
			"external": {Error: "refusal", Passes: 42, Stream: "ignored"},
		},
		Compatibility: []CompatRequest{{"t1text", "warning"}}, GeneratedFonts: []string{"larm"},
		ReencodedInputs: []ReencodedInput{{"a.tex", "latin1", "before", "after"}},
		HookFallbacks:   []HookFallback{{"caption", "cause", nil}}, IpeGraphics: []IpeGraphic{{"a.ipe", "PDF"}},
		Products: &Products{"attempt", "main.pdf", []Degradation{{"engine", "alert", "why", "effect"}}},
	}
	const expected = `{
		"id":"<&", "draw":9007199254740993, "qualified":false,
		"scope":"Diagnostic extraction; independent paper coverage and fidelity still require review",
		"equation_alias_adapter":false, "amsmath_adapter":false, "footnote_adapter":true,
		"graphics_adapter":true, "table_adapter":true, "page_total_adapter":true, "source_repairs":0,
		"layout_adapters":{"classic_table_rules":false},
		"results":{"control":{"compiled":true,"passes":2,"undefined_references":true,"unresolved_references_or_rerun":false,
			"errors":["! first"],"settling_errors":["! settled"],"stream":"rejected","extraction_error":""},
			"external":{"compiled":false,"error":"refusal"}},
		"compatibility":[{"shim":"t1text","cause":"warning"}], "generated_fonts":["larm"],
		"reencoded_inputs":[{"path":"a.tex","sha256":"before","encoding":"latin1","reencoded_sha256":"after"}],
		"hook_fallbacks":[{"class":"caption","cause":"cause","lost":[]}],"ipe_graphics":[{"path":"a.ipe","how":"PDF"}],
		"execution":{"jobs":2,"cache":"disabled for diagnostic paper probes","seconds":1.0},
		"products":{"probe":"attempt","pdf":"main.pdf","degradations":[{"layer":"engine","level":"alert","reason":"why","effect":"effect"}]}
	}`
	data, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	var restored ProbeReport
	if err = json.Unmarshal(data, &restored); err != nil {
		t.Fatal(err)
	}
	assertRecord(t, restored.Record(), expected)
	record := report.Record()
	execution := record["execution"].(map[string]any)
	control := record["results"].(map[string]any)["control"].(map[string]any)
	for _, n := range []any{record["draw"], record["source_repairs"], execution["jobs"], control["passes"]} {
		if _, ok := n.(int64); !ok {
			t.Fatalf("integer field has type %T", n)
		}
	}
	if _, ok := execution["seconds"].(float64); !ok {
		t.Fatalf("seconds has type %T", execution["seconds"])
	}
	report.Results["control"].Errors[0] = "changed"
	delete(report.Results, "external")
	report.Compatibility[0].Shim = ""
	report.ReencodedInputs[0].SHA256 = ""
	report.GeneratedFonts[0] = ""
	report.HookFallbacks[0].Cause = ""
	report.IpeGraphics[0].How = ""
	report.Products.PDF, report.Products.Degradations[0].Reason = "", ""
	assertRecord(t, record, expected)
}

func TestZeroReportAndOptionalFields(t *testing.T) {
	record := (ProbeReport{}).Record()
	if _, present := record["products"]; present {
		t.Fatal("zero report includes products")
	}
	for _, name := range []string{"compatibility", "generated_fonts", "reencoded_inputs", "hook_fallbacks", "ipe_graphics"} {
		assertRecord(t, record[name], "[]")
	}
	assertRecord(t, record["results"], "{}")
	assertRecord(t, (BuildResult{ExtractionError: "ignored"}).record(),
		`{"compiled":false,"errors":[],"passes":0,"undefined_references":false,"unresolved_references_or_rerun":false}`)
	assertRecord(t, (Products{}).Record(), `{"degradations":[],"probe":"","pdf":""}`)
	assertRecord(t, recordList([]EPSAsset{{OutputSHA256: "ignored"}, {Output: "file", Conversion: "copy", Ipe: "PDF"}}),
		`[{"input":"","input_sha256":""},{"input":"","input_sha256":"","output":"file","output_sha256":"","conversion":"copy","ipe":"PDF"}]`)
	assertRecord(t, recordList([]Dependency{{"z", "1"}, {"a", "2"}}), `[{"path":"z","sha256":"1"},{"path":"a","sha256":"2"}]`)
}

func TestProbeSnapshotOwnsNestedData(t *testing.T) {
	p := &Probe{options: Options{ExternalOnly: true}, compatibility: []CompatRequest{{Shim: "shim"}},
		hookFallbacks: []HookFallback{{Lost: []string{"first"}}}, ipeGraphics: []IpeGraphic{{How: "how"}},
		degradations: []Degradation{{Reason: "reason"}}}
	files := []ReencodedInput{{Path: "a.tex"}}
	fonts := []string{"font"}
	p.recordReencoded(files)
	p.recordGeneratedFonts(fonts)
	files[0].Path, fonts[0] = "", ""
	built := []BuildResult{{Errors: []string{"error"}, SettlingErrors: []string{"settling"}}}
	report := p.report(built, time.Now())
	products := p.Products()
	built[0].Errors[0], built[0].SettlingErrors[0] = "", ""
	p.compatibility[0].Shim, p.hookFallbacks[0].Lost[0], p.ipeGraphics[0].How = "", "", ""
	p.degradations[0].Reason, p.generatedFonts[0], p.reencoded[0].Path = "", "", ""
	result := report.Results["external"]
	if result.Errors[0] != "error" || result.SettlingErrors[0] != "settling" || report.Compatibility[0].Shim != "shim" ||
		report.HookFallbacks[0].Lost[0] != "first" || report.IpeGraphics[0].How != "how" || products.Degradations[0].Reason != "reason" ||
		report.GeneratedFonts[0] != "font" || report.ReencodedInputs[0].Path != "a.tex" {
		t.Fatalf("snapshot changed: %+v, %+v", report, products)
	}
	host := &Host{Given: "given", SearchPath: []string{"tex"}, BibPath: []string{"bib"}, BstPath: []string{"bst"}}
	cloned := host.clone()
	host.SearchPath[0], host.BibPath[0], host.BstPath[0], host.Given = "", "", "", ""
	if cloned.Given != "given" || cloned.SearchPath[0] != "tex" || cloned.BibPath[0] != "bib" || cloned.BstPath[0] != "bst" {
		t.Fatalf("host changed: %+v", cloned)
	}
}

func TestManifestRefusalsAndOwnership(t *testing.T) {
	for _, tc := range []struct {
		raw  map[string]any
		want stagefail.Failure
	}{
		{nil, stagefail.Failure{Message: `key not found: "zip_sha256"`, Lookup: true}},
		{map[string]any{"files": []any{false, nil}}, stagefail.Failure{Message: "expected an object, got bool"}},
		{map[string]any{"files": []any{nil}}, stagefail.Failure{Message: "expected an object, got <nil>"}},
	} {
		id, err := SourceIdentity(tc.raw)
		if id != (Identity{}) || !errors.Is(err, tc.want) {
			t.Errorf("identity(%v) = %+v, %#v; want %#v", tc.raw, id, err, tc.want)
		}
	}
	rawFile := map[string]any{"path": "main.tex", "sha256": true, "directory": []any{}}
	raw := map[string]any{"files": []any{rawFile}, "main": true, "zip_sha256": nil}
	m := decodeManifest(raw)
	rawFile["path"] = nil
	if !reflect.DeepEqual(m, Manifest{Files: []ManifestFile{{Path: "main.tex"}}}) {
		t.Fatalf("manifest: %#v", m)
	}
	id, err := SourceIdentity(raw)
	if err != nil || id != (Identity{}) {
		t.Fatalf("present null digest: %+v, %v", id, err)
	}
	if decodeManifest(nil).Files != nil || decodeManifest(map[string]any{"files": []any{}}).Files == nil {
		t.Fatal("manifest lost absent versus empty files")
	}
}

func TestRunReturnsOriginalDoctorRefusalFirst(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing-lualatex")
	_, err := Run(Options{Engine: missing, Jobs: -1}, t.TempDir())
	var failure texsandbox.Failure
	if !errors.As(err, &failure) || err.Error() != "Missing engine: "+missing {
		t.Fatalf("got %#v", err)
	}
}

// The source manifest is the inventory of the root the probe was given: two roots never share one.
func TestSourceManifestReadsTheGivenRoot(t *testing.T) {
	directory, root, other := t.TempDir(), t.TempDir(), t.TempDir()
	writeSeedFixture(t, filepath.Join(root, "VERSION"), "4.2.0")
	writeSeedFixture(t, filepath.Join(root, "tex", "relatex-compat.sty"), "layer")
	writeSeedFixture(t, filepath.Join(other, "VERSION"), "9.9.9")
	for _, run := range []struct{ root, version string }{{root, "4.2.0"}, {other, "9.9.9"}} {
		writeSourceManifest(directory, run.root, &texsandbox.Doctor{})
		data, err := os.ReadFile(filepath.Join(directory, "source-manifest.json"))
		if err != nil {
			t.Fatal(err)
		}
		value, err := canonjson.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		record := object(value)
		files := object(record["files"])
		if record["version"] != run.version || (run.root == root) != (files["tex/relatex-compat.sty"] != nil) {
			t.Fatalf("%s gave %v", run.root, record)
		}
	}
}

func TestUninitializedProbeReturnsNoProducts(t *testing.T) {
	var absent *Probe
	for _, p := range []*Probe{absent, {}} {
		if _, err := p.Probe(); !errors.Is(err, (stagefail.Failure{Message: missingPrerequisites})) {
			t.Fatalf("uninitialized probe: %v", err)
		}
	}
	assertRecord(t, absent.Products().Record(), `{"degradations":[],"probe":"","pdf":""}`)
}

func TestStageDecodesReceiptAndSettlingFlags(t *testing.T) {
	const data = `{"command":["run"],"exit":2,"signal":9,"seconds":1.5,"timeout":true,"settled":true,"PersistentRerun":true}`
	var stage Stage
	if err := json.Unmarshal([]byte(data), &stage); err != nil {
		t.Fatal(err)
	}
	if !stage.PersistentRerun {
		t.Fatal("lost persistent rerun flag")
	}
	assertRecord(t, stage.Record(), `{"command":["run"],"exit":2,"signal":9,"seconds":1.5,"timeout":true,"settled":true}`)
	encoded, err := json.Marshal(stage)
	if err != nil {
		t.Fatal(err)
	}
	var decoded Stage
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(decoded, stage) {
		t.Fatalf("stage round trip: got %+v, want %+v", decoded, stage)
	}
}

func TestReceiptBytes(t *testing.T) {
	words := []string{"run", "<&"}
	signal := int64(9)
	stage := Stage{Receipt: command.Receipt{Command: words, HasExit: true, Signal: &signal, Seconds: 2}}
	record := stage.Record()
	words[0], signal = "changed", 15
	assertRecord(t, record, `{"command":["run","<&"],"exit":0,"signal":9,"seconds":2.0,"timeout":false}`)
	stage.Command, stage.Signal, stage.HasExit, stage.Timeout = nil, nil, false, true
	path := filepath.Join(t.TempDir(), "receipt.json")
	stage.writeReceipt(path)
	const ordinary = "{\n  \"command\": [\n\n  ],\n  \"exit\": null,\n  \"signal\": null,\n  \"timeout\": true,\n  \"seconds\": 2.0\n}\n"
	if got := readTestFile(t, path); got != ordinary {
		t.Fatalf("ordinary receipt: %q", got)
	}
	stage.Settled, stage.PersistentRerun = true, true
	stage.writeReceipt(path)
	const settled = "{\n  \"command\": [\n\n  ],\n  \"exit\": null,\n  \"seconds\": 2.0,\n  \"settled\": true,\n  \"signal\": null,\n  \"timeout\": true\n}\n"
	if got := readTestFile(t, path); got != settled {
		t.Fatalf("settled receipt: %q", got)
	}
}

func readTestFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestSettledAndSettleReportBytes(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settled.json")
	for _, tc := range []struct {
		state    settledState
		expected string
	}{
		{settledState{Compatibility: []CompatRequest{{"ignored", "plain"}}}, `{"files":{},"key":"","schema_version":""}`},
		{settledState{Key: "k", SchemaVersion: settleVersion, Bibliography: "b", CompatibilityKey: "c"},
			`{"bibliography":"b","compatibility":[],"compatibility_key":"c","files":{},"key":"k","schema_version":"relatex-settle-7"}`},
		{settledState{Bibliography: "b", CompatibilityKey: "c", Compatibility: []CompatRequest{{"t1text", "why"}}, Files: map[string]string{"z": "1", "a": "2"}},
			`{"bibliography":"b","compatibility":[{"cause":"why","shim":"t1text"}],"compatibility_key":"c","files":{"a":"2","z":"1"},"key":"","schema_version":""}`},
	} {
		writeSettledState(path, tc.state)
		checkCanonicalFile(t, path, tc.expected)
		state, ok := readSettledState(path)
		if !ok {
			t.Fatal("refused own record", tc.expected)
		}
		writeSettledState(path, state)
		checkCanonicalFile(t, path, tc.expected)
	}
	for _, raw := range []string{`{"bibliography":"b","compatibility_key":"k"}`, `{"bibliography":"b","compatibility_key":"k","compatibility":null}`,
		`{"bibliography":"b","compatibility":[]}`, `{"files":{"a":4}}`, `{}` + " trailing"} {
		writeSeedFixture(t, path, raw)
		if _, ok := readSettledState(path); ok {
			t.Fatalf("accepted %s", raw)
		}
	}
	path = filepath.Join(dir, "settle.json")
	for _, tc := range []struct {
		report   settleReport
		expected string
	}{
		{settleReport{Status: "reused"}, `{"key":"","schema_version":"","seconds":0.0,"status":"reused"}`},
		{settleReport{Key: "k", Passes: new(int64(0)), Files: new(0), Seconds: 1, Status: "settled"},
			`{"files":0,"key":"k","passes":0,"schema_version":"","seconds":1.0,"status":"settled"}`},
		{settleReport{Passes: new(int64(1)), Status: "failed", Reason: "reason"},
			`{"key":"","passes":1,"reason":"reason","schema_version":"","seconds":0.0,"status":"failed"}`},
	} {
		writeSettleReport(path, tc.report)
		checkCanonicalFile(t, path, tc.expected)
	}
}

func checkCanonicalFile(t *testing.T, path, expected string) {
	t.Helper()
	value, err := canonjson.Decode(strings.NewReader(expected))
	if err != nil {
		t.Fatal(err)
	}
	data, err := canonjson.Pretty(value)
	if err != nil {
		t.Fatal(err)
	}
	if got := readTestFile(t, path); got != string(data)+"\n" {
		t.Fatalf("%s: %q; want %s", path, got, data)
	}
}

func TestNestedRefusalScopes(t *testing.T) {
	ordinary := stagefail.Failure{Message: "ordinary"}
	lookup := stagefail.Failure{Message: "lookup", Lookup: true}
	fatal := errors.New("fatal")
	for _, cause := range []error{ordinary, lookup, fatal} {
		t.Run(cause.Error(), func(t *testing.T) {
			var build, stream BuildResult
			seed := &Seed{}
			report := settleReport{}
			for _, call := range []func(){
				func() { defer failedBuild(&build); panic(cause) },
				func() { defer rejectedStream(BuildResult{Compiled: true, Passes: 2}, &stream); panic(cause) },
				func() { defer unsettled(&seed, &report); panic(cause) },
			} {
				err := func() (err error) { defer stagefail.RecoverError(&err); call(); return nil }()
				if errors.Is(cause, ordinary) && err != nil || !errors.Is(cause, ordinary) && !errors.Is(err, cause) {
					t.Fatalf("returned %#v for %#v", err, cause)
				}
			}
			if errors.Is(cause, ordinary) && (build.Error != "ordinary" || stream.Stream != "rejected" || stream.ExtractionError != "ordinary" ||
				stream.Passes != 2 || !stream.Compiled || seed != nil || report.Status != "failed" || report.Reason != "ordinary") {
				t.Fatalf("recoverable refusal lost: %+v, %+v, %+v", build, stream, report)
			}
			if !errors.Is(cause, ordinary) && (build.Error != "" || stream.Stream != "" || seed == nil || report.Status != "") {
				t.Fatal("fatal refusal altered partial results")
			}
		})
	}
}

func TestSeedKeyWireTuples(t *testing.T) {
	m := Manifest{ZipSHA256: "zip", Files: []ManifestFile{{"z.bib", "old", false}, {"dir", "d", true}, {"z.bib", "new", false}}}
	p := &Probe{main: "a.tex", manifest: m, options: Options{CompatibilityKey: "search"}, doctor: &texsandbox.Doctor{Report: map[string]any{"fingerprint": "tools"}}}
	for _, tc := range []struct {
		got, tuple string
		size       int
	}{
		{filepath.Base(seedDirectory(m, p.main, "/paper")), `["a.tex","/paper"]`, 16},
		{filepath.Base(seedDirectory(m, p.main, "")), `["a.tex","","zip",{"dir":"d","z.bib":"new"}]`, 16},
		{p.settleKey(), `["relatex-settle-7","a.tex",[["z.bib","old",false],["dir","d",true],["z.bib","new",false]],"tools","search"]`, 64},
		{p.bibliographyInputs(), `[["z.bib","old"],["z.bib","new"]]`, 64},
		{p.keptLayerKey(nil), `["search",[]]`, 64},
		{p.keptLayerKey([]CompatRequest{{"t1text", "why"}}), `["search",[{"cause":"why","shim":"t1text"}],"tools",[["z.bib","old"],["z.bib","new"]]]`, 64},
	} {
		if want := hexDigest([]byte(tc.tuple))[:tc.size]; tc.got != want {
			t.Errorf("digest of %s: got %s, want %s", tc.tuple, tc.got, want)
		}
	}
}

func TestCommandReceiptOwnsArgumentsAndPreservesStartRefusal(t *testing.T) {
	dir := t.TempDir()
	args := []string{os.Args[0], "-test.run=^$"}
	receipt, err := command.RunReceipt(args, dir, filepath.Join(dir, "run.log"), time.Minute, nil)
	if err != nil || !receipt.HasExit || receipt.Exit != 0 || receipt.Signal != nil || receipt.Timeout {
		t.Fatalf("command receipt: %+v, %v", receipt, err)
	}
	args[1] = "changed"
	if receipt.Command[1] != "-test.run=^$" {
		t.Fatal("command retained caller's argument list")
	}
	log := filepath.Join(dir, "absent", "log")
	_, err = command.RunReceipt([]string{filepath.Join(dir, "absent-tool")}, dir, log, time.Minute, nil)
	var failure stagefail.Failure
	_, expected := os.Create(log)
	if !errors.As(err, &failure) || failure.Lookup || err.Error() != expected.Error() {
		t.Fatalf("command start refusal: %#v, want %v", err, expected)
	}
}

func TestNewProbeRefusalOrder(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture for kpsewhich")
	}
	dir := t.TempDir()
	t.Setenv("RELATEX_CACHE_ROOT", dir)
	t.Setenv("PATH", dir)
	for _, name := range []string{"lualatex", "kpsewhich", "pdftotext", "pdftoppm"} {
		script := "#!/bin/sh\necho version\n"
		if name == "kpsewhich" {
			script = `#!/bin/sh
if [ "$1" = "--version" ]; then echo version; exit; fi
shift
for name do
  file="$RELATEX_CACHE_ROOT/$name"
  : > "$file"
  echo "$file"
done
`
		}
		file := filepath.Join(dir, name)
		if err := os.WriteFile(file, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	engine := filepath.Join(dir, "lualatex")
	archive := t.TempDir()
	work := t.TempDir()
	for _, tc := range []struct {
		jobs              int64
		inventory, reason string
	}{
		{-1, "invalid", "Build jobs must be between 1 and 8"},
		{9, `null`, "Build jobs must be between 1 and 8"},
		{2, `{} []`, "decode json: trailing data after the value"},
		{2, `[]`, "expected an object, got []interface {}"},
		{2, `{"main":"bad$","files":[42,false]}`, "expected an object, got int64"},
		{2, `{"main":"bad$","files":[]}`, "Main filename contains unsupported TeX input characters"},
	} {
		writeSeedFixture(t, filepath.Join(archive, "inventory.json"), tc.inventory)
		probe, err := NewProbe(Options{Archive: archive, Engine: engine, Jobs: tc.jobs}, work)
		if probe != nil || !errors.Is(err, (stagefail.Failure{Message: tc.reason})) {
			t.Fatalf("new probe(%d, %s) = %v, %#v; want %q", tc.jobs, tc.inventory, probe, err, tc.reason)
		}
	}
	entries, err := os.ReadDir(work)
	if err != nil || len(entries) != 0 {
		t.Fatalf("created an attempt before validating input: %v %v", entries, err)
	}
}

func TestBuildStrategiesReturnsFirstRefusalInStrategyOrder(t *testing.T) {
	lookup := stagefail.Failure{Message: "missing control field", Lookup: true}
	for _, first := range []error{lookup, errors.New("control toolchain failure")} {
		externalDone := make(chan struct{})
		variant := func(strategy string) BuildResult {
			if strategy == "control" {
				<-externalDone
				panic(first)
			}
			defer close(externalDone)
			panic(errors.New("external toolchain failure"))
		}
		err := func() (err error) {
			defer stagefail.RecoverError(&err)
			buildStrategies([]string{"control", "external"}, 2, variant)
			return nil
		}()
		if !errors.Is(err, first) {
			t.Fatalf("worker refusal: %#v, want %#v", err, first)
		}
	}
}
