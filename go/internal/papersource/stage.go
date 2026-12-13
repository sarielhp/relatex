package papersource

import (
	"os"
	"path/filepath"

	// The recorded kernel crossing stays until the protected architecture ratchet shrinks it; the
	// resource root itself travels through papersource.Source.
	_ "github.com/sarielhp/relatex/internal/authormath"
	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/diagnostics"
	"github.com/sarielhp/relatex/internal/glyphowner"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/schema"
	// The recorded kernel crossing stays until the protected architecture ratchet shrinks it; the
	// resource root travels through papersource.Source.
	_ "github.com/sarielhp/relatex/internal/sourcefonts"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// Reconcile reinspects the probe and writes the document, provenance and diagnostics.
func Reconcile(root, probe, out string, options Options) (ReconcileResult, error) {
	diags, err := newStageDiagnostics(root)
	if err != nil {
		return ReconcileResult{}, err
	}
	source, err := New(root, probe, options, diags)
	if err != nil {
		return ReconcileResult{}, err
	}
	document, err := source.Document()
	if err != nil {
		return ReconcileResult{}, err
	}
	provenance, err := source.Provenance()
	if err != nil {
		return ReconcileResult{}, err
	}
	owners, err := source.GlyphOwners(document)
	if err != nil {
		return ReconcileResult{}, err
	}
	if err = writeStageOutputs(root, out, document, provenance, diags, source.ChapterPages(document), source.PageList(document, owners)); err != nil {
		return ReconcileResult{}, err
	}
	if owners != nil {
		if err := glyphowner.Write(filepath.Join(out, glyphowner.File), owners); err != nil {
			return ReconcileResult{}, failuref("%v", err)
		}
	}
	return ReconcileResult{Nodes: int64(len(document.Nodes)), Qualified: false}, nil
}

func newStageDiagnostics(root string) (*diagnostics.Diagnostics, error) {
	profile, err := diagnostics.LoadProfile(root)
	if err != nil {
		return nil, failuref("%v", err)
	}
	return diagnostics.New(profile, nil, false), nil
}

func writeStageOutputs(root, out string, document *paperdoc.Document, provenance Provenance,
	diags *diagnostics.Diagnostics, chapterPages ChapterPages, pageList PageList) error {
	docMap := document.Map()
	provMap := encodeProvenance(provenance)
	diagsMap := diags.Map()
	if err := ValidateContracts(root, diagsMap, provMap); err != nil {
		return err
	}
	outputs := map[string]map[string]any{
		"document.json":    docMap,
		"provenance.json":  provMap,
		"diagnostics.json": diagsMap,
		ChapterPagesFile:   encodeChapterPages(chapterPages),
		PageListFile:       encodePageList(pageList),
	}
	for name, value := range outputs {
		if err := canonjson.WriteFile(filepath.Join(out, name), value); err != nil {
			return failuref("%v", err)
		}
	}
	return nil
}

// ValidateContracts checks the serialized diagnostics and provenance against the reconcile schemas.
func ValidateContracts(root string, diagnosticsData, provenance map[string]any) error {
	if err := validateContract(root, "reconcile-diagnostics.schema.json", diagnosticsData); err != nil {
		return err
	}
	return validateContract(root, "reconcile-provenance.schema.json", provenance)
}

func validateContract(root, name string, value map[string]any) (err error) {
	file, err := os.Open(filepath.Join(root, "schemas", name))
	if err != nil {
		return failuref("%v", err)
	}
	defer func() { _ = file.Close() }()
	raw, err := canonjson.Decode(file)
	if err != nil {
		return failuref("%v", err)
	}
	contract, err := readObject(raw)
	if err != nil {
		return err
	}
	defer stagefail.Recover(&err) // The shared schema checker still signals refusals through stagefail.
	schema.Validate(value, contract, "$")
	return nil
}
