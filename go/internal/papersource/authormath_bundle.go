package papersource

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/sarielhp/relatex/internal/authorhints"
	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/diagnostics"
	"github.com/sarielhp/relatex/internal/fspath"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
	"github.com/sarielhp/relatex/internal/schema"
)

const (
	// MathVerificationFile is the precomputed math-verification record stored inside a probe
	// directory and sealed with a SHA-256 inside CollectorBundle (decision 206).
	MathVerificationFile = "math-verification.json"
	// MathVerificationSchema identifies the versioned format of math-verification.json.
	MathVerificationSchema = "relatex.math-verification/v1"
)

var (
	// ErrMissingMathVerification is returned when math-verification.json is absent and no TeX
	// engine is configured on the Source.
	ErrMissingMathVerification = errors.New("precomputed math verification missing and no TeX engine configured")
	// ErrInvalidMathVerification is returned when math-verification.json is corrupt, uses an
	// unsupported schema version, or does not match the document being reconciled.
	ErrInvalidMathVerification = errors.New("invalid precomputed math verification")
)

// PrecomputeOptions configures PrecomputeMathVerification during pipeline.Collect.
type PrecomputeOptions struct {
	Root        string
	ProbeDir    string
	Engine      string
	SourceFonts bool
	AuthorMath  bool
	// Hints reads the author's hint files (optional).
	Hints authorhints.Reader
	// Areas are the construct areas plugged into reading and document assembly.
	Areas reading.Areas
	// FormulaTeXProjectDir optionally caches formula-TeX verdicts in
	// <dir>/_cache/formula-tex.jsonl; empty falls back to the package-level FormulaTeXProjectDir.
	FormulaTeXProjectDir string
}

// PrecomputedMath holds pre-verified author-math and formula-TeX results recorded during
// pipeline.Collect so papersource.Reconcile / ExportFromBundle invokes LuaLaTeX zero times.
type PrecomputedMath struct {
	SchemaVersion string
	AuthorMath    bool
	Author        *PrecomputedAuthorMath
	FormulaTeX    PrecomputedFormulaTeX
}

// PrecomputedAuthorMath stores verified author-math outputs for one probe.
type PrecomputedAuthorMath struct {
	Macros   map[string]any
	Packages []string
	Nodes    map[string]PrecomputedAuthorNode
	Reasons  []AuthorMathReason
}

// PrecomputedAuthorNode binds one math node's verified TeX map to its inspection key and MathML
// digest so stale or mismatched records are refused.
type PrecomputedAuthorNode struct {
	InspectionKey string
	MathMLSHA256  string
	TeX           map[string]any
}

// PrecomputedFormulaTeX stores verified derived formula-TeX outputs for one probe.
type PrecomputedFormulaTeX struct {
	Formulas int
	Verified int
	TopClass string
	Nodes    map[string]PrecomputedFormulaNode
}

// PrecomputedFormulaNode binds one math node's verified formula_tex map (nil when unverified)
// to its MathML digest so stale or mismatched records are refused.
type PrecomputedFormulaNode struct {
	MathMLSHA256 string
	TeX          map[string]any
}

// PrecomputeMathVerification runs author-math and formula-TeX verification with TeXLive and
// writes probe/math-verification.json atomically so later Reconcile / ExportFromBundle runs
// invoke LuaLaTeX zero times.
func PrecomputeMathVerification(opts PrecomputeOptions) (err error) {
	defer schema.Recover(&err)
	if opts.Engine == "" {
		return fmt.Errorf("%w: PrecomputeMathVerification requires a TeX engine", ErrMissingMathVerification)
	}
	diags, err := newStageDiagnostics(opts.Root)
	if err != nil {
		return err
	}
	s, err := New(opts.Root, opts.ProbeDir, Options{
		SourceFonts: opts.SourceFonts,
		AuthorMath:  opts.AuthorMath,
		Engine:      opts.Engine,
		Hints:       opts.Hints,
		Areas:       opts.Areas,
	}, diags)
	if err != nil {
		return err
	}
	inspection, document, err := s.prepareMathDocument()
	if err != nil {
		return err
	}
	pm, err := s.computePrecomputedMath(inspection, document, opts.FormulaTeXProjectDir)
	if err != nil {
		return err
	}
	data, err := canonjson.Marshal(encodePrecomputedMath(pm))
	if err != nil {
		return fmt.Errorf("marshal %s: %w", MathVerificationFile, err)
	}
	return canonjson.WriteAtomic(filepath.Join(s.directory, MathVerificationFile), data)
}

func (s *Source) prepareMathDocument() (inspectionRecord, *paperdoc.Document, error) {
	if err := s.verifyArtifacts(); err != nil {
		return inspectionRecord{}, nil, err
	}
	stages := s.stages[s.adapter]
	pass := len(stages)
	s.streamPath = fmt.Sprintf("%s/output/pass-%d.jsonl", s.adapter, pass)
	tree, err := s.printTree()
	if err != nil {
		return inspectionRecord{}, nil, err
	}
	inspect, err := s.loadAndInspectStream(stages[pass-1], pass, tree, s.glyphMap())
	if err != nil {
		return inspectionRecord{}, nil, err
	}
	s.slotBlocks, s.flowBlocks, s.retention = inspect.SlotBlocks, inspect.FlowBlocks, inspect.Occurrences
	s.ownerHints = readOwnerHints(inspect.OwnerStream)
	s.inspectionSHA = inspect.InspectionSHA
	s.leads = continuationLeads(inspect.Reading)
	s.blockPages = firstPages(inspect.Reading)
	s.pageSets, s.pageLabels = blockPageSets(inspect.Reading), printedLabels(inspect.PageLabels)
	crops, inventory, err := s.prepareMediaAssets(inspect.record.reading)
	if err != nil {
		return inspectionRecord{}, nil, err
	}
	s.pictures, s.crops = crops.Pictures, crops.Files
	hints, err := s.authorHints()
	if err != nil {
		return inspectionRecord{}, nil, err
	}
	id := s.selected.ID
	document, err := paperdoc.BuildFromInspection(inspect.record.Map(), paperdoc.BuildInput{
		Root:     s.Root,
		Identity: paperdoc.Identity{ID: &id, InputSHA256: s.inputSHA},
		Assets:   inventory, Floats: s.areas.ReadFloats(inspect.Tree, inspect.contextBoxes),
		Diagnostics: s.diagnostics, Hints: hints,
	})
	if err != nil {
		return inspectionRecord{}, nil, err
	}
	s.addFlowProvenance(document, inspect.Reading, tree)
	if s.adapter == "external" {
		if err := s.projectFrontmatter(inspect, document); err != nil {
			return inspectionRecord{}, nil, err
		}
	}
	return inspect.record, document, nil
}

func (s *Source) computePrecomputedMath(inspection inspectionRecord, document *paperdoc.Document, projectDir string) (*PrecomputedMath, error) {
	pm := &PrecomputedMath{SchemaVersion: MathVerificationSchema}
	if s.authorMath && s.adapter == "external" {
		author, err := s.computePrecomputedAuthor(inspection, document)
		if err != nil {
			return nil, err
		}
		pm.AuthorMath = true
		pm.Author = author
	}
	ftex, err := s.computePrecomputedFormulaTeX(document, projectDir)
	if err != nil {
		return nil, err
	}
	pm.FormulaTeX = ftex
	return pm, nil
}

func (s *Source) computePrecomputedAuthor(inspection inspectionRecord, document *paperdoc.Document) (*PrecomputedAuthorMath, error) {
	work, err := command.ReadScratch("math-verification-")
	if err != nil {
		return nil, err
	}
	reasons, err := applyAuthorMath(s.Root, inspection, document, s.sourceFile, work, s.engine)
	if err != nil {
		return nil, err
	}
	macros, _ := document.Extra["math_macros"].(map[string]any)
	if macros == nil {
		macros = map[string]any{}
	}
	packages := []string{}
	if rawPackages, ok := document.Extra["math_packages"].([]any); ok {
		packages = make([]string, len(rawPackages))
		for i, raw := range rawPackages {
			packages[i], _ = raw.(string)
		}
	}
	nodes := map[string]PrecomputedAuthorNode{}
	for _, id := range slices.Sorted(maps.Keys(document.Nodes)) {
		node := document.Nodes[id]
		if node == nil || node.Type != "math" || node.MathML == nil {
			continue
		}
		nodes[id] = PrecomputedAuthorNode{
			InspectionKey: nodeInspectionKey(node),
			MathMLSHA256:  digest([]byte(*node.MathML)),
			TeX:           node.Tex,
		}
	}
	return &PrecomputedAuthorMath{Macros: macros, Packages: packages, Nodes: nodes, Reasons: reasons}, nil
}

func (s *Source) computePrecomputedFormulaTeX(document *paperdoc.Document, projectDir string) (PrecomputedFormulaTeX, error) {
	if err := s.markRaisedFormulas(document); err != nil {
		return PrecomputedFormulaTeX{}, err
	}
	if err := s.writeLetterStyles(document); err != nil {
		return PrecomputedFormulaTeX{}, err
	}
	work, err := command.ReadScratch("formula-tex-")
	if err != nil {
		return PrecomputedFormulaTeX{}, err
	}
	if projectDir == "" {
		projectDir = FormulaTeXProjectDir
	}
	summary, err := checkFormulaTeX(s.Root, document, work, s.engine, projectDir)
	if err != nil {
		return PrecomputedFormulaTeX{}, err
	}
	nodes := map[string]PrecomputedFormulaNode{}
	for _, id := range slices.Sorted(maps.Keys(document.Nodes)) {
		node := document.Nodes[id]
		if node == nil || node.Type != "math" || node.MathML == nil {
			continue
		}
		nodes[id] = PrecomputedFormulaNode{
			MathMLSHA256: digest([]byte(*node.MathML)),
			TeX:          node.FormulaTeX,
		}
	}
	var topClass string
	if summary.Formulas > summary.Verified {
		topClass = summary.Classes()[0]
	}
	return PrecomputedFormulaTeX{Formulas: summary.Formulas, Verified: summary.Verified, TopClass: topClass, Nodes: nodes}, nil
}

func (s *Source) loadMathVerification() (*PrecomputedMath, bool, error) {
	candidate := filepath.Join(s.directory, MathVerificationFile)
	if _, err := os.Lstat(candidate); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("%w: %w", ErrInvalidMathVerification, err)
	}
	path, err := fspath.Real(candidate)
	if err != nil {
		return nil, false, fmt.Errorf("%w: %w", ErrInvalidMathVerification, err)
	}
	if !fspath.Inside(s.directory, path) {
		return nil, false, fmt.Errorf("%w: %s escapes probe directory", ErrInvalidMathVerification, MathVerificationFile)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false, fmt.Errorf("%w: %w", ErrInvalidMathVerification, err)
	}
	pm, err := decodePrecomputedMath(data)
	if err != nil {
		return nil, false, err
	}
	return pm, true, nil
}

func (s *Source) applyPrecomputedAuthorMath(pm *PrecomputedMath, document *paperdoc.Document) error {
	if !pm.AuthorMath || pm.Author == nil {
		return fmt.Errorf("%w: author math was not precomputed", ErrInvalidMathVerification)
	}
	ids := slices.Sorted(maps.Keys(document.Nodes))
	count := 0
	for _, id := range ids {
		node := document.Nodes[id]
		if node == nil || node.Type != "math" {
			continue
		}
		if node.MathML == nil {
			return missingKey("mathml")
		}
		entry, ok := pm.Author.Nodes[id]
		if !ok {
			return fmt.Errorf("%w: missing author-math entry for node %q", ErrInvalidMathVerification, id)
		}
		if entry.InspectionKey != nodeInspectionKey(node) || entry.MathMLSHA256 != digest([]byte(*node.MathML)) {
			return fmt.Errorf("%w: author-math mismatch for node %q", ErrInvalidMathVerification, id)
		}
		count++
	}
	if count != len(pm.Author.Nodes) {
		return fmt.Errorf("%w: author-math node count %d does not match document %d", ErrInvalidMathVerification, len(pm.Author.Nodes), count)
	}
	setDocumentExtra(document, "math_macros", pm.Author.Macros)
	packages := make([]any, len(pm.Author.Packages))
	for i, name := range pm.Author.Packages {
		packages[i] = name
	}
	setDocumentExtra(document, "math_packages", packages)
	for id, entry := range pm.Author.Nodes {
		document.Nodes[id].Tex = entry.TeX
	}
	recordAuthorMathDiagnostics(s.diagnostics, pm.Author.Reasons)
	return nil
}

func (s *Source) applyPrecomputedFormulaTeX(pm *PrecomputedMath, document *paperdoc.Document) error {
	ids := slices.Sorted(maps.Keys(document.Nodes))
	count := 0
	for _, id := range ids {
		node := document.Nodes[id]
		if node == nil || node.Type != "math" || node.MathML == nil {
			continue
		}
		entry, ok := pm.FormulaTeX.Nodes[id]
		if !ok {
			return fmt.Errorf("%w: missing formula-TeX entry for node %q", ErrInvalidMathVerification, id)
		}
		if entry.MathMLSHA256 != digest([]byte(*node.MathML)) {
			return fmt.Errorf("%w: formula-TeX MathML mismatch for node %q", ErrInvalidMathVerification, id)
		}
		count++
	}
	if count != len(pm.FormulaTeX.Nodes) || count != pm.FormulaTeX.Formulas {
		return fmt.Errorf("%w: formula-TeX count (%d/%d) does not match document %d",
			ErrInvalidMathVerification, len(pm.FormulaTeX.Nodes), pm.FormulaTeX.Formulas, count)
	}
	for id, entry := range pm.FormulaTeX.Nodes {
		if entry.TeX != nil {
			document.Nodes[id].FormulaTeX = entry.TeX
		}
	}
	recordFormulaTeXDiagnostic(s.diagnostics, pm.FormulaTeX.Formulas, pm.FormulaTeX.Verified, pm.FormulaTeX.TopClass)
	return nil
}

func recordAuthorMathDiagnostics(diags *diagnostics.Diagnostics, reasons []AuthorMathReason) {
	for _, entry := range reasons {
		plural := "s"
		if entry.Count == 1 {
			plural = ""
		}
		diags.Add(entry.Reason, fmt.Sprintf("%d formula%s keep the TeX derived from MathML in Markdown", entry.Count, plural), nil)
	}
}

func recordFormulaTeXDiagnostic(diags *diagnostics.Diagnostics, formulas, verified int, topClass string) {
	if missing := formulas - verified; missing > 0 {
		diags.Add("math.formula_tex_unverified", fmt.Sprintf("%d of %d formulas have no TeX written from their MathML: "+
			"it did not typeset to the same MathML (most often: %s)", missing, formulas, topClass), nil)
	}
}

func encodePrecomputedMath(pm *PrecomputedMath) map[string]any {
	out := map[string]any{
		"schema_version": pm.SchemaVersion,
		"author_math":    pm.AuthorMath,
		"formula_tex":    encodePrecomputedFormulaTeX(pm.FormulaTeX),
	}
	if pm.Author != nil {
		out["author"] = encodePrecomputedAuthor(pm.Author)
	}
	return out
}

func encodePrecomputedAuthor(author *PrecomputedAuthorMath) map[string]any {
	macros := author.Macros
	if macros == nil {
		macros = map[string]any{}
	}
	packages := make([]any, len(author.Packages))
	for i, name := range author.Packages {
		packages[i] = name
	}
	nodes := make(map[string]any, len(author.Nodes))
	for id, entry := range author.Nodes {
		nodes[id] = map[string]any{
			"inspection_key": entry.InspectionKey,
			"mathml_sha256":  entry.MathMLSHA256,
			"tex":            entry.TeX,
		}
	}
	reasons := make([]any, len(author.Reasons))
	for i, r := range author.Reasons {
		reasons[i] = map[string]any{"reason": r.Reason, "count": int64(r.Count)}
	}
	return map[string]any{"macros": macros, "packages": packages, "nodes": nodes, "reasons": reasons}
}

func encodePrecomputedFormulaTeX(ftex PrecomputedFormulaTeX) map[string]any {
	nodes := make(map[string]any, len(ftex.Nodes))
	for id, entry := range ftex.Nodes {
		item := map[string]any{"mathml_sha256": entry.MathMLSHA256}
		if entry.TeX != nil {
			item["tex"] = entry.TeX
		}
		nodes[id] = item
	}
	out := map[string]any{
		"formulas": int64(ftex.Formulas),
		"verified": int64(ftex.Verified),
		"nodes":    nodes,
	}
	if ftex.TopClass != "" {
		out["top_class"] = ftex.TopClass
	}
	return out
}

func decodePrecomputedMath(data []byte) (*PrecomputedMath, error) {
	raw, err := canonjson.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%w: decode %s: %w", ErrInvalidMathVerification, MathVerificationFile, err)
	}
	root, ok := raw.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%w: expected JSON object", ErrInvalidMathVerification)
	}
	version, _ := root["schema_version"].(string)
	if version != MathVerificationSchema {
		return nil, fmt.Errorf("%w: unsupported schema_version %q", ErrInvalidMathVerification, version)
	}
	authorMath, ok := root["author_math"].(bool)
	if !ok {
		return nil, fmt.Errorf("%w: author_math must be a boolean", ErrInvalidMathVerification)
	}
	pm := &PrecomputedMath{SchemaVersion: version, AuthorMath: authorMath}
	if authorMath {
		author, aErr := decodePrecomputedAuthor(root["author"])
		if aErr != nil {
			return nil, aErr
		}
		pm.Author = author
	} else if _, present := root["author"]; present && root["author"] != nil {
		return nil, fmt.Errorf("%w: unexpected author payload when author_math is false", ErrInvalidMathVerification)
	}
	ftex, fErr := decodePrecomputedFormulaTeX(root["formula_tex"])
	if fErr != nil {
		return nil, fErr
	}
	pm.FormulaTeX = ftex
	return pm, nil
}

func decodePrecomputedAuthor(raw any) (*PrecomputedAuthorMath, error) {
	obj, ok := raw.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%w: author must be an object", ErrInvalidMathVerification)
	}
	macros, ok := obj["macros"].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%w: author.macros must be an object", ErrInvalidMathVerification)
	}
	packages, err := decodeStringSlice(obj["packages"], "author.packages")
	if err != nil {
		return nil, err
	}
	nodes, err := decodeAuthorNodes(obj["nodes"])
	if err != nil {
		return nil, err
	}
	reasons, err := decodeAuthorReasons(obj["reasons"])
	if err != nil {
		return nil, err
	}
	return &PrecomputedAuthorMath{Macros: macros, Packages: packages, Nodes: nodes, Reasons: reasons}, nil
}

func decodeAuthorNodes(raw any) (map[string]PrecomputedAuthorNode, error) {
	obj, ok := raw.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%w: author.nodes must be an object", ErrInvalidMathVerification)
	}
	nodes := make(map[string]PrecomputedAuthorNode, len(obj))
	for id, value := range obj {
		row, ok := value.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%w: author.nodes[%q] must be an object", ErrInvalidMathVerification, id)
		}
		key, ok := row["inspection_key"].(string)
		if !ok {
			return nil, fmt.Errorf("%w: author.nodes[%q].inspection_key must be a string", ErrInvalidMathVerification, id)
		}
		sha, ok := row["mathml_sha256"].(string)
		if !ok || sha == "" {
			return nil, fmt.Errorf("%w: author.nodes[%q].mathml_sha256 must be a non-empty string", ErrInvalidMathVerification, id)
		}
		tex, ok := row["tex"].(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%w: author.nodes[%q].tex must be an object", ErrInvalidMathVerification, id)
		}
		nodes[id] = PrecomputedAuthorNode{InspectionKey: key, MathMLSHA256: sha, TeX: tex}
	}
	return nodes, nil
}

func decodeAuthorReasons(raw any) ([]AuthorMathReason, error) {
	items, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("%w: author.reasons must be an array", ErrInvalidMathVerification)
	}
	reasons := make([]AuthorMathReason, len(items))
	for i, item := range items {
		row, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%w: author.reasons[%d] must be an object", ErrInvalidMathVerification, i)
		}
		reason, ok := row["reason"].(string)
		if !ok || reason == "" {
			return nil, fmt.Errorf("%w: author.reasons[%d].reason must be a non-empty string", ErrInvalidMathVerification, i)
		}
		count, ok := row["count"].(int64)
		if !ok || count < 0 {
			return nil, fmt.Errorf("%w: author.reasons[%d].count must be a non-negative integer", ErrInvalidMathVerification, i)
		}
		reasons[i] = AuthorMathReason{Reason: reason, Count: int(count)}
	}
	return reasons, nil
}

func decodePrecomputedFormulaTeX(raw any) (PrecomputedFormulaTeX, error) {
	obj, ok := raw.(map[string]any)
	if !ok {
		return PrecomputedFormulaTeX{}, fmt.Errorf("%w: formula_tex must be an object", ErrInvalidMathVerification)
	}
	formulas, ok := obj["formulas"].(int64)
	if !ok || formulas < 0 {
		return PrecomputedFormulaTeX{}, fmt.Errorf("%w: formula_tex.formulas must be a non-negative integer", ErrInvalidMathVerification)
	}
	verified, ok := obj["verified"].(int64)
	if !ok || verified < 0 || verified > formulas {
		return PrecomputedFormulaTeX{}, fmt.Errorf("%w: formula_tex.verified out of range", ErrInvalidMathVerification)
	}
	topClass, _ := obj["top_class"].(string)
	if rawTop, present := obj["top_class"]; present && rawTop != nil {
		if _, isStr := rawTop.(string); !isStr {
			return PrecomputedFormulaTeX{}, fmt.Errorf("%w: formula_tex.top_class must be a string", ErrInvalidMathVerification)
		}
	}
	if formulas > verified && topClass == "" {
		return PrecomputedFormulaTeX{}, fmt.Errorf("%w: formula_tex.top_class required when unverified formulas exist", ErrInvalidMathVerification)
	}
	nodes, verifiedCount, err := decodeFormulaNodes(obj["nodes"])
	if err != nil {
		return PrecomputedFormulaTeX{}, err
	}
	if int64(len(nodes)) != formulas || int64(verifiedCount) != verified {
		return PrecomputedFormulaTeX{}, fmt.Errorf("%w: formula_tex counts do not match nodes", ErrInvalidMathVerification)
	}
	return PrecomputedFormulaTeX{Formulas: int(formulas), Verified: int(verified), TopClass: topClass, Nodes: nodes}, nil
}

func decodeFormulaNodes(raw any) (map[string]PrecomputedFormulaNode, int, error) {
	obj, ok := raw.(map[string]any)
	if !ok {
		return nil, 0, fmt.Errorf("%w: formula_tex.nodes must be an object", ErrInvalidMathVerification)
	}
	nodes := make(map[string]PrecomputedFormulaNode, len(obj))
	verifiedCount := 0
	for id, value := range obj {
		row, ok := value.(map[string]any)
		if !ok {
			return nil, 0, fmt.Errorf("%w: formula_tex.nodes[%q] must be an object", ErrInvalidMathVerification, id)
		}
		sha, ok := row["mathml_sha256"].(string)
		if !ok || sha == "" {
			return nil, 0, fmt.Errorf("%w: formula_tex.nodes[%q].mathml_sha256 must be a non-empty string", ErrInvalidMathVerification, id)
		}
		var tex map[string]any
		if rawTeX, present := row["tex"]; present && rawTeX != nil {
			var isMap bool
			tex, isMap = rawTeX.(map[string]any)
			if !isMap {
				return nil, 0, fmt.Errorf("%w: formula_tex.nodes[%q].tex must be an object", ErrInvalidMathVerification, id)
			}
			verifiedCount++
		}
		nodes[id] = PrecomputedFormulaNode{MathMLSHA256: sha, TeX: tex}
	}
	return nodes, verifiedCount, nil
}

func decodeStringSlice(raw any, field string) ([]string, error) {
	items, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("%w: %s must be an array", ErrInvalidMathVerification, field)
	}
	out := make([]string, len(items))
	for i, item := range items {
		s, ok := item.(string)
		if !ok {
			return nil, fmt.Errorf("%w: %s[%d] must be a string", ErrInvalidMathVerification, field, i)
		}
		out[i] = s
	}
	return out, nil
}
