// Package textstyle is the Go port of Relatex::TextStyle: the observed NFSS declarations of
// the text fonts. The pure catalog, inference, and run-merging types and functions live in
// stylemodel (model layer); textstyle aliases and delegates to them for callers.
package textstyle

import "github.com/sarielhp/relatex/internal/stylemodel"

// FontDecl is one declared text font record from the collector stream.
type FontDecl = stylemodel.FontDecl

// FontConflict is one NFSS font conflict record from the collector stream.
type FontConflict = stylemodel.FontConflict

// FlowItem is one item of a flow_candidate record.
type FlowItem = stylemodel.FlowItem

// FlowCandidate is one flow_candidate record from the collector stream.
type FlowCandidate = stylemodel.FlowCandidate

// TextRun is one merged styled or unstyled text run.
type TextRun = stylemodel.TextRun

// BuildCatalog validates declared fonts, substitutions, and usage against typed stream inputs.
func BuildCatalog(decls []FontDecl, conflicts []FontConflict, candidates []FlowCandidate) (map[int64]stylemodel.Style, error) {
	return stylemodel.BuildCatalog(decls, conflicts, candidates)
}

// InferUnobservedStyle supplies the face properties of a direct TeX font.
func InferUnobservedStyle(font int64, name string, size int64, catalog map[int64]stylemodel.Style) (stylemodel.Style, bool) {
	return stylemodel.InferUnobservedStyle(font, name, size, catalog)
}

// MergeTextRuns joins consecutive flow items of one style into typed TextRuns.
func MergeTextRuns(items []FlowItem, catalog map[int64]stylemodel.Style, trim bool) ([]TextRun, error) {
	return stylemodel.MergeTextRuns(items, catalog, trim)
}
