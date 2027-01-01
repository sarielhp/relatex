package engine

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/sarielhp/relatex/internal/artifacts"
	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/texsandbox"
)

// ManifestFile is one file entry from an archive's inventory.json.
type ManifestFile struct {
	Path      string
	SHA256    string
	Directory bool
}

// Manifest is the archive inventory read by NewProbe and SourceIdentityTyped.
type Manifest struct {
	Main      string
	ZipSHA256 string
	Files     []ManifestFile
}

// Identity is the archive identity (id and draw).
type Identity struct {
	ID   string
	Draw int64
}

// Stage is one executed command receipt (TeX pass, bibliography, index, EPS helper).
type Stage struct {
	command.Receipt
	Settled         bool
	PersistentRerun bool
}

// MarshalJSON includes the settling flags alongside the embedded receipt.
func (s Stage) MarshalJSON() ([]byte, error) {
	record := s.Receipt.Record()
	record["Settled"] = s.Settled
	record["PersistentRerun"] = s.PersistentRerun
	return json.Marshal(record)
}

// UnmarshalJSON reads the settling flags alongside the embedded receipt.
func (s *Stage) UnmarshalJSON(data []byte) error {
	var flags struct {
		Settled         bool
		PersistentRerun bool
	}
	flags.Settled, flags.PersistentRerun = s.Settled, s.PersistentRerun
	if err := json.Unmarshal(data, &flags); err != nil {
		return err
	}
	if err := s.Receipt.UnmarshalJSON(data); err != nil {
		return err
	}
	s.Settled, s.PersistentRerun = flags.Settled, flags.PersistentRerun
	return nil
}

// Degradation is one engine-layer degradation notice.
type Degradation struct {
	Layer  string
	Level  string
	Reason string
	Effect string
}

// CompatRequest is one compatibility shim applied with its cause.
type CompatRequest struct {
	Shim  string
	Cause string
}

// ReencodedInput is one legacy-encoded source file re-encoded to UTF-8.
type ReencodedInput struct {
	Path            string
	Encoding        string
	SHA256          string
	ReencodedSHA256 string
}

// EPSAsset is one converted or copied EPS/PS/PSTEX/Ipe figure asset record.
type EPSAsset struct {
	Input        string
	InputSHA256  string
	Output       string
	OutputSHA256 string
	Conversion   string
	Ipe          string
}

// IpeGraphic is one converted .ipe figure recorded in probe.json.
type IpeGraphic struct {
	Path string
	How  string
}

// Dependency is one external input file recorded by TeX's -recorder.
type Dependency struct {
	Path   string
	SHA256 string
}

// BuildResult is the diagnosis of one build strategy (control or external).
type BuildResult struct {
	Compiled                    bool
	Passes                      int64
	UnresolvedReferencesOrRerun bool
	UndefinedReferences         bool
	Errors                      []string
	SettlingErrors              []string
	Error                       string
	Stream                      string
	ExtractionError             string
}

// Products is engine-products.json: the probe directory, external PDF path and degradations.
type Products struct {
	Probe        string
	PDF          string
	Degradations []Degradation
}

// ProbeReport is probe.json (and Run's result).
type ProbeReport struct {
	Identity        Identity
	Results         map[string]BuildResult
	Compatibility   []CompatRequest
	ReencodedInputs []ReencodedInput
	HookFallbacks   []HookFallback
	GeneratedFonts  []string
	IpeGraphics     []IpeGraphic
	Jobs            int64
	Seconds         float64
	Products        *Products
}

func fail(format string, args ...any) { stagefail.Fail(format, args...) }

func stripText(text string) string { return strings.Trim(text, " \t\n\v\f\r\x00") }

func check(err error) {
	if err != nil {
		stagefail.Fail("%v", err)
	}
}

// writeJSON is Relatex.write_canonical_json.
func writeJSON(path string, value any) { check(canonjson.WriteFile(path, value)) }

func readManifest(path string) Manifest {
	file, err := os.Open(path)
	check(err)
	defer func() { _ = file.Close() }()
	value, err := canonjson.Decode(file)
	check(err)
	return decodeManifest(object(value))
}

func object(value any) map[string]any {
	m, ok := value.(map[string]any)
	if !ok {
		stagefail.Fail("expected an object, got %T", value)
	}
	return m
}

func decodeManifest(m map[string]any) Manifest {
	var manifest Manifest
	manifest.Main, _ = m["main"].(string)
	manifest.ZipSHA256, _ = m["zip_sha256"].(string)
	if files, ok := m["files"].([]any); ok {
		manifest.Files = make([]ManifestFile, len(files))
		for i, item := range files {
			file := object(item)
			entry := &manifest.Files[i]
			entry.Path, _ = file["path"].(string)
			entry.SHA256, _ = file["sha256"].(string)
			entry.Directory = file["directory"] == true
		}
	}
	return manifest
}

// SourceIdentity reads the inventory identity used in the engine stage key. It names the main file
// too (a recognized archive's id is already its main file's): the archive of a folder holding two
// papers is the same whichever of them is built.
func SourceIdentity(manifest map[string]any) (_ Identity, err error) {
	defer stagefail.Recover(&err)
	id := SourceIdentityTyped(decodeManifest(manifest))
	if _, present := manifest["zip_sha256"]; !present && id.ID == "" {
		stagefail.LookupFail("zip_sha256")
	}
	if main, _ := manifest["main"].(string); main != "" && id.ID == manifest["zip_sha256"] {
		id.ID += "/" + main
	}
	return id, nil
}

// Record returns the identity's JSON object for the pipeline configuration.
func (id Identity) Record() map[string]any {
	return map[string]any{"id": id.ID, "draw": id.Draw}
}

func runCommand(args []string, dir, log string, timeout time.Duration, env map[string]string) Stage {
	receipt, err := command.RunReceipt(args, dir, log, timeout, env)
	if err != nil {
		panic(err) // The enclosing build decides which refusals are recoverable.
	}
	return Stage{Receipt: receipt}
}

// Record encodes the command and its optional settling evidence. PersistentRerun is a diagnosis hint.
func (s Stage) Record() map[string]any {
	record := s.Receipt.Record()
	if s.Settled {
		record["settled"] = true
	}
	return record
}

// The initial receipt is insertion-ordered. Settling rewrites it as canonical JSON.
func (s Stage) writeReceipt(path string) {
	record := s.Record()
	if s.Settled {
		writeJSON(path, record)
		return
	}
	command.WriteReceipt(path, record)
}

func recoverableFailure(recovered any) (stagefail.Failure, bool) {
	if recovered == nil {
		return stagefail.Failure{}, false
	}
	failure, ok := recovered.(stagefail.Failure)
	if !ok || failure.Lookup {
		panic(recovered)
	}
	return failure, true
}

// failedBuild is variant's rescue of Relatex::Failure.
func failedBuild(result *BuildResult) {
	failure, ok := recoverableFailure(recover())
	if !ok {
		return
	}
	*result = BuildResult{Compiled: false, Error: failure.Message}
}

// rejectedStream rescues a page-count failure on the external build.
func rejectedStream(result BuildResult, counted *BuildResult) {
	failure, ok := recoverableFailure(recover())
	if !ok {
		return
	}
	result.Stream = "rejected"
	result.ExtractionError = failure.Message
	*counted = result
}

// unsettled turns a failed settling build into no seed: relatex's builds converge without one.
func unsettled(seed **Seed, report *settleReport) {
	failure, ok := recoverableFailure(recover())
	if !ok {
		return
	}
	report.Status = "failed"
	report.Reason = failure.Message
	*seed = nil
}

func writeSourceManifest(directory, root string, doctor *texsandbox.Doctor) {
	writeJSON(filepath.Join(directory, "source-manifest.json"), map[string]any{
		"version":   version(root),
		"toolchain": doctor.Fingerprint(),
		"files":     artifacts.FileManifest(root, "lib", "tex", "schemas", "profiles", "test"),
	})
}

func writeSelectedPaper(directory, main, zipSHA string, entry Identity) {
	writeJSON(filepath.Join(directory, "selected-paper.json"), map[string]any{
		"selected_main": main,
		"zip_sha256":    zipSHA,
		"id":            entry.ID,
		"draw":          entry.Draw,
	})
}

func (a EPSAsset) record() map[string]any {
	m := map[string]any{"input": a.Input, "input_sha256": a.InputSHA256}
	if a.Output != "" {
		m["output"], m["output_sha256"] = a.Output, a.OutputSHA256
	}
	if a.Conversion != "" {
		m["conversion"] = a.Conversion
	}
	if a.Ipe != "" {
		m["ipe"] = a.Ipe
	}
	return m
}

func (d Dependency) record() map[string]any {
	return map[string]any{"path": d.Path, "sha256": d.SHA256}
}

func recordList[T interface{ record() map[string]any }](items []T) []any {
	rows := make([]any, len(items))
	for i, item := range items {
		rows[i] = item.record()
	}
	return rows
}

func (r BuildResult) record() map[string]any {
	if r.Error != "" {
		return map[string]any{"compiled": r.Compiled, "error": r.Error}
	}
	m := map[string]any{
		"compiled":                       r.Compiled,
		"passes":                         r.Passes,
		"unresolved_references_or_rerun": r.UnresolvedReferencesOrRerun,
		"undefined_references":           r.UndefinedReferences,
		"errors":                         canonjson.Strings(r.Errors),
	}
	if len(r.SettlingErrors) > 0 {
		m["settling_errors"] = canonjson.Strings(r.SettlingErrors)
	}
	if r.Stream != "" {
		m["stream"] = r.Stream
		m["extraction_error"] = r.ExtractionError
	}
	return m
}

// Record returns a detached products record for engine-products.json.
func (p Products) Record() map[string]any {
	return map[string]any{"probe": p.Probe, "pdf": p.PDF, "degradations": recordList(p.Degradations)}
}

func (d Degradation) record() map[string]any {
	return map[string]any{"layer": d.Layer, "level": d.Level, "reason": d.Reason, "effect": d.Effect}
}

func (r ReencodedInput) record() map[string]any {
	return map[string]any{"path": r.Path, "encoding": r.Encoding, "sha256": r.SHA256, "reencoded_sha256": r.ReencodedSHA256}
}

func (g IpeGraphic) record() map[string]any {
	return map[string]any{"path": g.Path, "how": g.How}
}

func (h HookFallback) record() map[string]any {
	return map[string]any{"class": h.Class, "cause": h.Cause, "lost": canonjson.Strings(h.Lost)}
}

func (r CompatRequest) record() map[string]any {
	return map[string]any{"shim": r.Shim, "cause": r.Cause}
}

// report snapshots both builds and the evidence collected across retries.
func (p *Probe) report(built []BuildResult, started time.Time) ProbeReport {
	p.lock.Lock()
	defer p.lock.Unlock()
	fonts := slices.Clone(p.generatedFonts)
	slices.Sort(fonts)
	fallbacks := slices.Clone(p.hookFallbacks)
	for i := range fallbacks {
		fallbacks[i].Lost = slices.Clone(fallbacks[i].Lost)
	}
	results := map[string]BuildResult{}
	for index, strategy := range p.strategies() {
		result := built[index]
		result.Errors = slices.Clone(result.Errors)
		result.SettlingErrors = slices.Clone(result.SettlingErrors)
		results[strategy] = result
	}
	return ProbeReport{
		Identity:        p.entry,
		Results:         results,
		Compatibility:   slices.Clone(p.compatibility),
		ReencodedInputs: append([]ReencodedInput{}, p.reencoded...),
		HookFallbacks:   fallbacks,
		GeneratedFonts:  fonts,
		IpeGraphics:     slices.Clone(p.ipeGraphics),
		Jobs:            p.options.Jobs,
		Seconds:         time.Since(started).Seconds(),
	}
}

// Record encodes the probe report and its optional products for the pipeline.
func (r ProbeReport) Record() map[string]any {
	results := make(map[string]any, len(r.Results))
	for strategy, br := range r.Results {
		results[strategy] = br.record()
	}
	report := map[string]any{
		"id":                     r.Identity.ID,
		"draw":                   r.Identity.Draw,
		"qualified":              false,
		"scope":                  "Diagnostic extraction; independent paper coverage and fidelity still require review",
		"equation_alias_adapter": false,
		"amsmath_adapter":        false,
		"footnote_adapter":       true,
		"graphics_adapter":       true,
		"table_adapter":          true,
		"page_total_adapter":     true,
		"source_repairs":         int64(0),
		"results":                results,
		"layout_adapters":        map[string]any{"classic_table_rules": false},
		"compatibility":          recordList(r.Compatibility),
		"reencoded_inputs":       recordList(r.ReencodedInputs),
		"hook_fallbacks":         recordList(r.HookFallbacks),
		"generated_fonts":        canonjson.Strings(r.GeneratedFonts),
		"ipe_graphics":           recordList(r.IpeGraphics),
		"execution": map[string]any{
			"jobs":    r.Jobs,
			"cache":   "disabled for diagnostic paper probes",
			"seconds": r.Seconds,
		},
	}
	if r.Products != nil {
		report["products"] = r.Products.Record()
	}
	return report
}
