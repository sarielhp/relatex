package paintmodel

import (
	"slices"
	"sort"

	"github.com/sarielhp/relatex/internal/canonjson"
)

// The proof versions of PDFRichTablePaint (the current one, with the precision and font
// bindings, and the older ones a stored document may hold) and their schemas.
const (
	RichVersion    = "table-paint-4"
	precisionProof = "table-paint-3"
	geometryProof  = "table-paint-2"
)

var richContracts = map[string]string{RichVersion: "table-paint-v4.schema.json", precisionProof: "table-paint-v3.schema.json",
	geometryProof: "table-paint-v2.schema.json"}

// DigestOf is the canonical JSON SHA-256 of a value (a grid's grid_sha256).
func DigestOf(value any) (string, error) {
	text, err := canonjson.Digest(value)
	if err != nil {
		return "", refusal("%v", err)
	}
	return text, nil
}

func validateClassicCoverage(ids, expected []string) error {
	sorted := slices.Clone(ids)
	sort.Strings(sorted)
	want := slices.Clone(expected)
	sort.Strings(want)
	if len(ids) == 0 || len(slices.Compact(slices.Clone(sorted))) != len(ids) || !slices.Equal(sorted, want) {
		return refusal("Table paint coverage differs")
	}
	return nil
}

func validateRichInventory(ids, expected []string) error {
	sorted := slices.Clone(ids)
	sort.Strings(sorted)
	want := slices.Clone(expected)
	sort.Strings(want)
	if !slices.Equal(sorted, want) || len(slices.Compact(slices.Clone(sorted))) != len(ids) {
		return refusal("Rich paint table inventory differs")
	}
	return nil
}

func validateFragmentPages(pages []int64) error {
	unique := slices.Compact(slices.Sorted(slices.Values(pages)))
	if len(pages) == 0 || !slices.Equal(pages, unique) {
		return refusal("Rich paint has empty or duplicate fragments")
	}
	return nil
}

// PageFragmentSummary holds one page fragment's trace digest and PDF atom binding IDs for page-level validation.
type PageFragmentSummary struct {
	TraceSHA256 string
	BindingIDs  []string
}

func validatePageFragmentSummaries(fragments []PageFragmentSummary) error {
	traces := []string{}
	ids := []string{}
	for _, fragment := range fragments {
		if !slices.Contains(traces, fragment.TraceSHA256) {
			traces = append(traces, fragment.TraceSHA256)
		}
		ids = append(ids, fragment.BindingIDs...)
	}
	if len(traces) != 1 {
		return refusal("Table paint traces differ on one page")
	}
	if len(slices.Compact(slices.Sorted(slices.Values(ids)))) != len(ids) {
		return refusal("Tables borrow the same PDF paint")
	}
	return nil
}
