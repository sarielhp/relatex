// Package textstyle is the Go port of Relatex::TextStyle: the observed NFSS declarations of
// the text fonts. It does not certify exact font resources or color.
package textstyle

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/stylemodel"
)

type textStyleError string

func (e textStyleError) Error() string { return string(e) }

const rubySpace = " \t\n\v\f\r\x00"

// FontDecl is one declared text font record from the collector stream.
type FontDecl struct {
	Seq   int64
	Font  int64
	Style stylemodel.Style
}

// FontConflict is one NFSS font conflict record from the collector stream.
type FontConflict struct {
	Seq      int64
	Font     int64
	HasFont  bool
	Fields   []string
	HasField bool
}

// FlowItem is one item of a flow_candidate record.
type FlowItem struct {
	Space    string
	Text     string
	HasStyle bool
	StyleID  int64
	RawStyle any
}

// FlowCandidate is one flow_candidate record from the collector stream.
type FlowCandidate struct {
	Seq       int64
	Owner     any
	Entity    any
	HasEntity bool
	Role      any
	Items     []FlowItem
}

// TextRun is one merged styled or unstyled text run.
type TextRun struct {
	Text  string
	Style *stylemodel.Style
}

// BuildCatalog validates declared fonts, substitutions, and usage against typed stream inputs.
func BuildCatalog(decls []FontDecl, conflicts []FontConflict, candidates []FlowCandidate) (map[int64]stylemodel.Style, error) {
	result := map[int64]stylemodel.Style{}
	declarations := map[int64]int64{}
	if err := declareFonts(decls, result, declarations); err != nil {
		return nil, err
	}
	if err := checkFontConflicts(conflicts, declarations); err != nil {
		return nil, err
	}
	if err := checkFontUses(candidates, declarations); err != nil {
		return nil, err
	}
	return result, nil
}

// declareFonts validates and records each declared font's style.
func declareFonts(decls []FontDecl, result map[int64]stylemodel.Style, declarations map[int64]int64) error {
	for _, d := range decls {
		if err := stylemodel.ValidateStyle(d.Style); err != nil {
			return err
		}
		if _, seen := result[d.Font]; seen || d.Font != d.Style.FontID {
			return textStyleError("Invalid or duplicate text font declaration")
		}
		result[d.Font] = d.Style
		declarations[d.Font] = d.Seq
	}
	return nil
}

// checkFontConflicts requires every NFSS conflict to name a declared font and known fields.
func checkFontConflicts(conflicts []FontConflict, declarations map[int64]int64) error {
	for _, c := range conflicts {
		declared, ok := declarations[c.Font]
		explained := c.HasFont && ok && c.Seq > declared && c.HasField && len(c.Fields) > 0
		for _, key := range c.Fields {
			explained = explained && slices.Contains(stylemodel.Fields, key)
		}
		if !explained {
			return textStyleError("Conflicting NFSS declarations for one font ID")
		}
	}
	return nil
}

// checkFontUses requires every styled item's font to be declared before its owner.
func checkFontUses(candidates []FlowCandidate, declarations map[int64]int64) error {
	for _, owner := range candidates {
		for _, item := range owner.Items {
			if !item.HasStyle {
				continue
			}
			seq, ok := declarations[item.StyleID]
			if !ok || seq >= owner.Seq {
				return textStyleError("Undeclared or premature text font use")
			}
		}
	}
	return nil
}

// InferUnobservedStyle supplies the face properties of a direct TeX font when its TFM face name is
// known (an Adobe PostScript or Computer Modern face) or its suffix matches a family already
// observed through NFSS. Its encoding stays explicitly unknown.
func InferUnobservedStyle(font int64, name string, size int64, catalog map[int64]stylemodel.Style) (stylemodel.Style, bool) {
	if font < 1 || size < 1 || name == "" {
		return stylemodel.Style{}, false
	}
	base, hasBase, family := familyStyle(name, catalog)
	var series, shape, generic string
	if face, ok := postscriptFace(name); ok {
		family, series, shape, generic = face[0], face[1], face[2], face[3]
	} else if hasBase {
		var ok bool
		if series, shape, ok = faceStyle(name[len(family):], base); !ok {
			return stylemodel.Style{}, false
		}
		generic = base.Generic
	} else {
		face, ok := computerModernFace(name)
		if !ok {
			return stylemodel.Style{}, false
		}
		family, series, shape, generic = face[0], face[1], face[2], face[3]
	}
	candidate := stylemodel.Style{
		Source:   "unobserved-tex-font-id",
		FontID:   font,
		FontName: name,
		SizeSP:   size,
		Encoding: "unknown",
		Family:   family,
		Series:   series,
		Shape:    shape,
		Generic:  generic,
	}
	if err := stylemodel.ValidateStyle(candidate); err != nil {
		return stylemodel.Style{}, false
	}
	return candidate, true
}

// computerModernFaces are the faces of Knuth's Computer Modern text fonts, named outside the
// NFSS family-series-shape scheme (cmti10 is cmr/m/it, as ot1cmr.fd declares): family, series,
// shape and generic family.
var computerModernFaces = map[string][4]string{
	"cmr": {"cmr", "m", "n", "serif"}, "cmti": {"cmr", "m", "it", "serif"}, "cmsl": {"cmr", "m", "sl", "serif"},
	"cmcsc": {"cmr", "m", "sc", "serif"}, "cmbx": {"cmr", "bx", "n", "serif"}, "cmbxti": {"cmr", "bx", "it", "serif"},
	"cmbxsl": {"cmr", "bx", "sl", "serif"}, "cmb": {"cmr", "b", "n", "serif"},
	"cmss": {"cmss", "m", "n", "sans-serif"}, "cmssi": {"cmss", "m", "sl", "sans-serif"},
	"cmssbx": {"cmss", "bx", "n", "sans-serif"}, "cmssdc": {"cmss", "sbc", "n", "sans-serif"}, "cmtt": {"cmtt", "m", "n", "monospace"},
	"cmitt": {"cmtt", "m", "it", "monospace"}, "cmsltt": {"cmtt", "m", "sl", "monospace"},
	"cmtcsc": {"cmtt", "m", "sc", "monospace"},
}

// computerModernFace reads a Computer Modern font name: a face name and its design size (cmti10).
func computerModernFace(name string) ([4]string, bool) {
	face := strings.TrimRight(name, "0123456789")
	if face == name {
		return [4]string{}, false
	}
	value, ok := computerModernFaces[face]
	return value, ok
}

// postscriptFamilies are the Adobe PostScript text families under their psnfss names, with the
// generic family each stands for.
var postscriptFamilies = map[string]string{
	"ptm": "serif", "ppl": "serif", "phv": "sans-serif", "pcr": "monospace",
}

// postscriptFaces are the face suffixes of those families: family-series-shape, as psnfss
// declares them.
var postscriptFaces = map[string][2]string{
	"": {"m", "n"}, "r": {"m", "n"}, "b": {"b", "n"}, "rc": {"m", "sc"}, "bc": {"b", "sc"},
	"ri": {"m", "it"}, "bi": {"b", "it"}, "ro": {"m", "sl"}, "o": {"m", "sl"}, "bo": {"b", "sl"},
}

// postscriptFace reads a PostScript family's TFM face name (ptmb, phvbc8t).
func postscriptFace(name string) ([4]string, bool) {
	if len(name) < 4 {
		return [4]string{}, false
	}
	family := name[:3]
	generic, ok := postscriptFamilies[family]
	if !ok {
		return [4]string{}, false
	}
	suffix := name[3:]
	if index := strings.IndexAny(suffix, "0123456789"); index >= 0 {
		suffix = suffix[:index]
	}
	face, ok := postscriptFaces[suffix]
	if !ok {
		return [4]string{}, false
	}
	return [4]string{family, face[0], face[1], generic}, true
}

func familyStyle(name string, catalog map[int64]stylemodel.Style) (stylemodel.Style, bool, string) {
	var selected stylemodel.Style
	found := false
	family := ""
	for _, style := range catalog {
		if len(style.Family) > len(family) && strings.HasPrefix(name, style.Family) {
			selected, found, family = style, true, style.Family
		}
	}
	return selected, found, family
}

func faceStyle(suffix string, base stylemodel.Style) (string, string, bool) {
	series := ""
	for _, candidate := range []string{"eb", "ub", "bx", "sb", "el", "ul", "b", "m", "l"} {
		if rest, ok := strings.CutPrefix(suffix, candidate); ok {
			series, suffix = candidate, rest
			break
		}
	}
	if series == "" {
		return "", "", false
	}
	shape := base.Shape
	if suffix != "" {
		if !slices.Contains([]string{"n", "it", "sl", "sc", "scit", "scsl"}, suffix) {
			return "", "", false
		}
		shape = suffix
	}
	return series, shape, true
}

// MergeTextRuns joins consecutive flow items of one style into typed TextRuns.
func MergeTextRuns(items []FlowItem, catalog map[int64]stylemodel.Style, trim bool) ([]TextRun, error) {
	runs := []TextRun{}
	for _, item := range items {
		var stylePtr *stylemodel.Style
		if item.HasStyle {
			s, ok := catalog[item.StyleID]
			if !ok {
				return nil, textStyleError("Undeclared cell text font")
			}
			copied := s
			stylePtr = &copied
		}
		text := item.Space + item.Text
		if len(runs) > 0 && sameTypedStyle(runs[len(runs)-1].Style, stylePtr) {
			runs[len(runs)-1].Text += text
			continue
		}
		runs = append(runs, TextRun{Text: text, Style: stylePtr})
	}
	if trim {
		runs = trimTypedRuns(runs)
	}
	return runs, nil
}

func sameTypedStyle(left, right *stylemodel.Style) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}

func trimTypedRuns(runs []TextRun) []TextRun {
	for len(runs) > 0 && strings.Trim(runs[0].Text, rubySpace) == "" {
		runs = runs[1:]
	}
	for len(runs) > 0 && strings.Trim(runs[len(runs)-1].Text, rubySpace) == "" {
		runs = runs[:len(runs)-1]
	}
	if len(runs) == 0 {
		return runs
	}
	runs[0].Text = strings.TrimLeft(runs[0].Text, rubySpace)
	runs[len(runs)-1].Text = strings.TrimRight(runs[len(runs)-1].Text, rubySpace)
	return runs
}
