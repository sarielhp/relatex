package cli

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/artifacts"
	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/evidence"
	"github.com/sarielhp/relatex/internal/exportwriter"
	"github.com/sarielhp/relatex/internal/fspath"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/pipeline"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/stream"
)

// streamLimit is Stream::LIMIT.
const streamLimit = 256 * 1024 * 1024

// stageReceipt is the decoded receipt of one completed pipeline stage.
type stageReceipt struct {
	configuration  any
	outputs        map[string]string
	manifestSHA256 string
	hasManifestSHA bool
}

// verificationProducts is VerificationProducts: a read-only view of a completed attempt's
// stage products, every file bound to the hash its receipt records.
type verificationProducts struct {
	root, attempt, output, probe string
	configuration                map[string]any
	stages                       map[string]stageReceipt
	resolvers                    map[string]*artifacts.Resolver
	published                    *artifacts.Resolver
	bindings                     map[string]string
	bindingOrder                 []string
	payload                      map[string]any
}

func newVerificationProducts(root, attempt, products string) *verificationProducts {
	v := &verificationProducts{root: root, attempt: realpath(attempt), stages: map[string]stageReceipt{}, resolvers: map[string]*artifacts.Resolver{},
		bindings: map[string]string{}}
	pipeline.ExpandAtRest(v.attempt)
	run := readJSON(filepath.Join(v.attempt, "run.json"))
	v.configuration = fetchMap(run, "configuration")
	formats, ok := v.configuration["formats"].([]any)
	valid := ok && len(formats) > 0
	for _, format := range formats {
		valid = valid && slices.Contains(exportwriter.Formats, toString(format))
	}
	if !valid {
		failRuntime("Completed conversion has invalid output formats")
	}
	if products == "" {
		products = fetchString(run, "product")
	}
	v.output = realpath(products)
	v.loadStages()
	if !equalValue(v.configuration, v.stages["export"].configuration) {
		failRuntime("Run configuration differs from bound export stage")
	}
	v.bindPublication()
	v.payload = readBundle(v.root, v.published.Resolve("document.json.gz"))
	if !equalValue(fetchValue(v.payload, "document"), readJSON(v.stage("reconcile", "document.json"))) {
		failRuntime("Published model differs from reconciliation stage")
	}
	engine := readJSON(v.stage("engine", "engine-products.json"))
	probe := artifacts.Relative(fetchString(engine, "probe"))
	v.probe = realpath(filepath.Join(v.stageRoot("engine"), probe))
	if !fspath.Inside(v.stageRoot("engine"), v.probe) {
		failRuntime("Engine probe escapes its stage")
	}
	v.verify()
	return v
}

func readJSON(path string) map[string]any {
	value, err := canonjson.Decode(strings.NewReader(string(readFile(path))))
	if err != nil {
		failRuntime("%s", jsonMessage(err))
	}
	return requireMap(value)
}

func (v *verificationProducts) stageRoot(name string) string {
	return filepath.Join(v.attempt, "layers", fmt.Sprintf("%02d-%s", slices.Index(layerOrder, name)+1, name))
}

func (v *verificationProducts) stage(name, relative string) string {
	resolver, ok := v.resolvers[name]
	if !ok {
		failRuntime("Missing required %s stage", name)
	}
	return resolver.Resolve(relative)
}

func (v *verificationProducts) stageFile(name, relative string) bool {
	artifacts.Relative(relative)
	_, ok := v.stages[name].outputs[relative]
	return ok
}

func (v *verificationProducts) bind(path, sha string) {
	if _, seen := v.bindings[path]; !seen {
		v.bindingOrder = append(v.bindingOrder, path)
	}
	v.bindings[path] = sha
}

// hashes is a receipt's outputs as names and their SHA-256.
func hashes(outputs map[string]any) map[string]string {
	result := map[string]string{}
	for name, value := range outputs {
		if entry, ok := value.(map[string]any); ok {
			value = entry["sha256"]
		}
		result[name] = toString(value)
	}
	return result
}

func (v *verificationProducts) loadStages() {
	for _, name := range layerOrder {
		path := filepath.Join(v.stageRoot(name), "stage.json")
		if !regular(path) {
			continue
		}
		receipt := readJSON(path)
		if receipt["layer"] != name || receipt["status"] != "complete" {
			failRuntime("Incomplete or mislabeled %s stage", name)
		}
		outputs := hashes(fetchMap(receipt, "outputs"))
		decoded := stageReceipt{outputs: outputs}
		if name == "export" {
			decoded.configuration = fetchValue(receipt, "configuration")
		}
		if result, ok := receipt["result"].(map[string]any); ok {
			if recorded, ok := result["manifest_sha256"].(string); ok {
				decoded.manifestSHA256, decoded.hasManifestSHA = recorded, true
			}
		}
		v.stages[name] = decoded
		v.bind(path, command.FileDigest(path))
		resolver := artifacts.New(v.stageRoot(name), outputs, nil)
		for relative, sha := range outputs {
			v.bind(resolver.Resolve(relative), sha)
		}
		v.resolvers[name] = resolver
	}
	missing := []string{}
	for _, name := range []string{"input", "engine", "reconcile", "export", "publish"} {
		if _, ok := v.stages[name]; !ok {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		failRuntime("Required conversion stages are missing: %s", strings.Join(missing, ", "))
	}
}

func (v *verificationProducts) bindPublication() {
	manifest := filepath.Join(v.output, "manifest.json")
	files := hashes(readJSON(manifest))
	v.published = artifacts.New(v.output, files, nil)
	for name, sha := range files {
		v.bind(v.published.Resolve(name), sha)
	}
	v.bind(manifest, command.FileDigest(manifest))
	for name, sha := range v.stages["export"].outputs {
		if files[name] != sha {
			failRuntime("Published export artifact differs: %s", name)
		}
	}
	entry := "html/index.html"
	if _, split := files["split/index.html"]; split {
		// A split book opens on its contents page, and its chapter files are the split's (decision 081).
		entry = "split/index.html"
		for name, sha := range files {
			if page, ok := strings.CutPrefix(name, "split/"); ok && strings.HasSuffix(page, ".html") && files[page] != sha {
				failRuntime("Published chapter file differs from the split: %s", page)
			}
		}
	}
	if index, ok := files["index.html"]; ok && index != files[entry] {
		failRuntime("Published entry page differs from HTML output")
	}
	if publish := v.stages["publish"]; publish.hasManifestSHA && publish.manifestSHA256 != v.bindings[manifest] {
		failRuntime("Published manifest differs from publish receipt")
	}
}

func (v *verificationProducts) verify() {
	for _, path := range v.bindingOrder {
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() || command.FileDigest(path) != v.bindings[path] {
			failRuntime("Acceptance artifact changed: %s", path)
		}
	}
}

func (v *verificationProducts) engineArtifact(relative string) string {
	return v.stage("engine", path.Join(filepath.Base(v.probe), relative))
}

// mathEvidence is ProductInspection#math_evidence: the node's formula in the native record
// stream it was reconciled from.
func (v *verificationProducts) mathEvidence(node *paperdoc.Node) (result ojson.Object, err error) {
	defer func() {
		if message, ok := failureMessage(recover()); ok {
			result = unavailableMathEvidence(message)
		}
	}()
	probe := readJSON(v.engineArtifact("probe.json"))
	pass := toString(fetchValue(fetchMap(fetchMap(probe, "results"), "external"), "passes"))
	streamPath := v.engineArtifact(fmt.Sprintf("external/output/pass-%s.jsonl", pass))
	stage := readJSON(v.engineArtifact(fmt.Sprintf("external/output/pass-%s-stage.json", pass)))
	loaded, err := stream.Load(streamPath, v.root, stage)
	if err != nil {
		return unavailableMathEvidence(err.Error()), nil
	}
	retention, err := evidence.MathReport(loaded.Records)
	if err != nil {
		var failure stagefail.Failure
		if errors.As(err, &failure) && !failure.Lookup {
			return unavailableMathEvidence(failure.Message), nil
		}
		return nil, err
	}
	var occurrence *evidence.MathOccurrenceResult
	for index, candidate := range retention.Occurrences {
		if equalValue(candidate.ID, node.Provenance.InspectionKey) {
			occurrence = &retention.Occurrences[index]
			break
		}
	}
	if occurrence == nil {
		return unavailableMathEvidence("Node occurrence has no matching retained evidence"), nil
	}
	formula := occurrence.Formula
	definitions := orderedLines(streamPath, func(row ojson.Object) bool {
		return row.Get("kind") == "math" && equalValue(row.Get("formula"), formula)
	})
	var expectedMathML any
	if node.MathML != nil {
		expectedMathML = *node.MathML
	}
	matched := false
	for _, row := range definitions {
		object, ok := row.(ojson.Object)
		if !ok {
			failRuntime("math definition row is not an object")
		}
		matched = matched || object.Get("mathml") == expectedMathML
	}
	if !matched {
		return unavailableMathEvidence("Node MathML differs from native definition"), nil
	}
	return ojson.Object{{"stream", streamPath}, {"stream_sha256", command.FileDigest(streamPath)},
		{"retention_status", retention.Status},
		{"occurrence", exportwriter.Ordered(occurrence.Map(), "id", "formula", "fragments", "pages")},
		{"definitions", withoutMathML(definitions)}, {"authored_cases", v.caseBindings(pass, formula)}}, nil
}

func unavailableMathEvidence(reason string) ojson.Object {
	return ojson.Object{{"status", "unavailable"}, {"reason", reason}}
}

// orderedLines are a JSON-lines file's rows the test selects, keys in the file's order.
func orderedLines(path string, test func(ojson.Object) bool) []any {
	file, err := os.Open(path)
	if err != nil {
		panic(systemCall(err))
	}
	defer func() { _ = file.Close() }()
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 1<<20), 1<<24)
	rows := []any{}
	for scanner.Scan() {
		value, err := ojson.Decode(strings.NewReader(scanner.Text()))
		if err != nil {
			failRuntime("%s", jsonMessage(err))
		}
		if row, ok := value.(ojson.Object); ok && test(row) {
			rows = append(rows, row)
		}
	}
	if err := scanner.Err(); err != nil {
		panic(systemCall(err))
	}
	return rows
}

func withoutMathML(rows []any) []any {
	result := make([]any, len(rows))
	for index, row := range rows {
		object, ok := row.(ojson.Object)
		if !ok {
			failRuntime("math definition row is not an object")
		}
		kept := ojson.Object{}
		for _, pair := range object {
			if pair.Key() != "mathml" {
				kept = append(kept, pair)
			}
		}
		result[index] = kept
	}
	return result
}

func (v *verificationProducts) caseBindings(pass string, formula any) []any {
	relative := path.Join(filepath.Base(v.probe), fmt.Sprintf("external/output/pass-%s.jsonl.feature-cases.jsonl", pass))
	if !v.stageFile("engine", relative) {
		return []any{}
	}
	path := v.stage("engine", relative)
	if info, err := os.Stat(path); err == nil && info.Size() > streamLimit {
		failRuntime("Authored case sidecar exceeds stream limit")
	}
	return withoutMathML(orderedLines(path, func(row ojson.Object) bool {
		return row.Get("kind") == "math" && equalValue(row.Get("formula"), formula)
	}))
}
