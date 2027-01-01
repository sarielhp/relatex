// Package sourcealt is what an author wrote in the LaTeX source about a figure (decision 096):
// graphicx's alt, actualtext and artifact keys (the LaTeX tagging project's), relatex's
// \relatexalt and acmart's \Description of the figure that holds a graphic, as the collector
// records them. These take precedence over the sidecar relatex/alt.toml (decision 086), except
// \relatexalt, which an author's or reviewed sidecar entry replaces (decision 125, amendment 2). The rule that turns them into an
// image's text alternative, its long description or its decorative mark lives here, so the HTML,
// EPUB and tagged PDF read the same values from document.json. It is in the model layer
// (decision 102): paperdoc applies the descriptions while it projects the document.
package sourcealt

import (
	"regexp"
	"strings"

	"github.com/sarielhp/relatex/internal/figdesc"
)

// ShortLimit is the longest text, in characters, used whole as an alternative; a longer
// description becomes the long description, with its first sentence (or its start) as the alt.
const ShortLimit = 150

// Description is one graphic's description from the source.
type Description struct {
	Alt        string // the short text alternative ("" when decorative)
	Long       string // the long description, when the author's text is longer than an alt
	Details    string // the longer description beside Long (decision 125), from \relatexalt only
	Decorative bool   // artifact, or alt={}: screen readers skip it
	Macro      bool   // from \relatexalt: the sidecar may replace it (provenance figdesc.SourceMacro)
	// Inferred: relatex derived it from what the source draws (a chess diagram's position, decision
	// 163); the sidecar may replace it like a \relatexalt (provenance figdesc.Inferred).
	Inferred bool
}

// Origin is where the source includes a graphic (decision 115): the file TeX was reading, as the
// source names it, and the line; for a graphic an author's macro includes, the macro's call.
type Origin struct {
	File string
	Line int64
}

// AltRecord is the typed representation of a graphic_alternative or merged picture_alternative row.
type AltRecord struct {
	HasAlt        bool
	Alt           string
	HasActualText bool
	ActualText    string
	HasArtifact   bool
	Artifact      bool
	HasFigure     bool
	Figure        int64
	Sub           int64 // 0 means not inside a subfigure
	Drawing       string
	Files         int64
	Ranks         int64
	FEN           string
	// Described is the description in an argument of the author's macro that places the graphic (decision 277).
	Described string
}

// FigureDescRecord is one figure_description record (acmart \Description).
type FigureDescRecord struct {
	Short       string
	Description string
}

// FigureAltRecord is one figure_alt record (\relatexalt).
type FigureAltRecord struct {
	Alt     string
	Short   string
	Details string
}

// StreamRow is one typed collector record relevant to sourcealt.
type StreamRow struct {
	Code      string
	HasUse    bool
	Use       int64
	HasFigure bool
	Figure    int64
	// Sub is the subfigure number of a figure_alt or figure_description record (0 outside subfigures).
	Sub         int64
	HasGraphic  bool
	Graphic     int64
	HasContext  bool
	Context     int64
	HasLine     bool
	Line        int64
	HasFile     bool
	File        string
	HasFilename bool
	Filename    string
	Alt         AltRecord
	FigureDesc  FigureDescRecord
	FigureAlt   FigureAltRecord
	HasDrawing  bool
	HasFiles    bool
	HasRanks    bool
	HasFEN      bool
}

// figureKey is the figure and subfigure of a \relatexalt or \Description (Sub 0 outside subfigures).
type figureKey struct{ Figure, Sub int64 }

// Evidence is the collector's records: each graphic use's keys and figure, each figure's
// and subfigure's \Description, each graphic use's place in the source.
type Evidence struct {
	uses     map[int64]AltRecord
	figures  map[figureKey]FigureDescRecord
	macros   map[figureKey]FigureAltRecord // each figure's \relatexalt
	pictures map[int64]AltRecord
	origins  map[int64]Origin
	// drawings are where each picture TeX drew (TikZ, picture) begins, by its context number.
	drawings map[int64]Origin
}

// ReadRecords collects typed sourcealt records in stream order.
func ReadRecords(rows []StreamRow) *Evidence {
	evidence := &Evidence{
		uses:     map[int64]AltRecord{},
		figures:  map[figureKey]FigureDescRecord{},
		macros:   map[figureKey]FigureAltRecord{},
		pictures: map[int64]AltRecord{},
		origins:  map[int64]Origin{},
		drawings: map[int64]Origin{},
	}
	for _, row := range rows {
		switch row.Code {
		case "graphic_alternative":
			if row.HasUse {
				evidence.uses[row.Use] = row.Alt
			}
		case "figure_description":
			if row.HasFigure {
				evidence.figures[figureKey{row.Figure, row.Sub}] = row.FigureDesc
			}
		case "figure_alt":
			if row.HasFigure {
				evidence.macros[figureKey{row.Figure, row.Sub}] = row.FigureAlt
			}
		case "picture_alternative":
			if row.HasGraphic {
				evidence.pictures[row.Graphic] = mergeAltRecord(evidence.pictures[row.Graphic], row)
			}
		case "graphic_origin":
			if row.HasUse && row.HasFile && row.HasLine && row.Line >= 1 {
				evidence.origins[row.Use] = Origin{File: row.File, Line: row.Line}
			}
		case "unsupported_graphic_source":
			evidence.addDrawingRecord(row)
		}
	}
	return evidence
}

func mergeAltRecord(base AltRecord, row StreamRow) AltRecord {
	if row.Alt.HasAlt {
		base.HasAlt, base.Alt = true, row.Alt.Alt
	}
	if row.Alt.HasActualText {
		base.HasActualText, base.ActualText = true, row.Alt.ActualText
	}
	if row.Alt.HasArtifact {
		base.HasArtifact, base.Artifact = true, row.Alt.Artifact
	}
	if row.Alt.HasFigure {
		base.HasFigure, base.Figure = true, row.Alt.Figure
	}
	if row.Alt.Sub != 0 {
		base.Sub = row.Alt.Sub
	}
	if row.Alt.Described != "" {
		base.Described = row.Alt.Described
	}
	if row.HasDrawing {
		base.Drawing = row.Alt.Drawing
	}
	if row.HasFiles {
		base.Files = row.Alt.Files
	}
	if row.HasRanks {
		base.Ranks = row.Alt.Ranks
	}
	if row.HasFEN {
		base.FEN = row.Alt.FEN
	}
	return base
}

func (e *Evidence) addDrawingRecord(row StreamRow) {
	file := strings.TrimPrefix(row.Filename, "./")
	if _, known := e.drawings[row.Context]; row.HasContext && row.HasFilename && row.HasLine && row.Line >= 1 && !known {
		e.drawings[row.Context] = Origin{File: file, Line: row.Line}
	}
}

// DrawingOriginOf returns where the source begins the picture of graphic context number.
func (e *Evidence) DrawingOriginOf(context int64) (Origin, bool) {
	if e == nil {
		return Origin{}, false
	}
	origin, ok := e.drawings[context]
	return origin, ok
}

// OriginFor returns where the source includes graphic use number.
func (e *Evidence) OriginFor(use int64) (Origin, bool) {
	if e == nil {
		return Origin{}, false
	}
	origin, ok := e.origins[use]
	return origin, ok
}

// ForUse returns the description of graphic use number.
func (e *Evidence) ForUse(use int64) (Description, bool) {
	if e == nil {
		return Description{}, false
	}
	return e.lookupRecord(e.uses, use, false)
}

// ForPictureID returns the description of the PGF picture with graphic context number.
func (e *Evidence) ForPictureID(graphic int64) (Description, bool) {
	if e == nil {
		return Description{}, false
	}
	if description, ok := e.lookupRecord(e.pictures, graphic, true); ok {
		return description, true
	}
	pic, ok := e.pictures[graphic]
	if !ok {
		return Description{}, false
	}
	return chessDesc(pic.Drawing, pic.Files, pic.Ranks, pic.FEN)
}

func (e *Evidence) lookupRecord(rows map[int64]AltRecord, number int64, picture bool) (Description, bool) {
	row, ok := rows[number]
	if !ok {
		return Description{}, false
	}
	keyed := row.HasAlt || row.HasActualText || row.HasArtifact
	return e.describeRecord(row, !picture || keyed)
}

func (e *Evidence) describeRecord(row AltRecord, descriptions bool) (Description, bool) {
	alt := Normalize(row.Alt)
	if Placeholder(alt) {
		return Description{}, false
	}
	if row.Artifact || (row.HasAlt && strings.TrimSpace(row.Alt) == "") {
		return Description{Decorative: true}, true
	}
	if alt != "" {
		return Description{Alt: alt}, true
	}
	if actual := Normalize(row.ActualText); actual != "" {
		return Description{Alt: actual}, true
	}
	if described, ok := Split("", row.Described); ok {
		return described, true
	}
	if !row.HasFigure {
		return Description{}, false
	}
	if row.Sub != 0 {
		if macroRec, ok := e.macros[figureKey{row.Figure, row.Sub}]; ok {
			if macro, found := MacroFromRecord(macroRec); found {
				return macro, true
			}
		}
	}
	if macroRec, ok := e.macros[figureKey{row.Figure, 0}]; ok {
		if macro, found := MacroFromRecord(macroRec); found {
			return macro, true
		}
	}
	described, ok := e.figures[figureKey{row.Figure, row.Sub}]
	if !ok {
		described, ok = e.figures[figureKey{row.Figure, 0}]
	}
	if !ok || !descriptions {
		return Description{}, false
	}
	return Split(described.Short, described.Description)
}

// Split is acmart's \Description[short]{long} as an alternative and a long description.
func Split(short, long string) (Description, bool) {
	short, long = Normalize(short), Normalize(long)
	switch {
	case short != "" && long != "" && long != short:
		return Description{Alt: short, Long: long}, true
	case short != "":
		return Description{Alt: short}, true
	case long == "":
		return Description{}, false
	case len([]rune(long)) <= ShortLimit:
		return Description{Alt: long}, true
	}
	return Description{Alt: Lead(long), Long: long}, true
}

// MacroFromRecord converts a typed figure_alt record (\relatexalt{alt}{short}[details]) into a Description.
func MacroFromRecord(row FigureAltRecord) (Description, bool) {
	alt := Normalize(row.Alt)
	if alt == "" || Placeholder(alt) {
		return Description{}, false
	}
	described := Description{Alt: alt, Long: Normalize(row.Short), Macro: true}
	if described.Long != "" {
		described.Details = Normalize(row.Details)
	}
	return described, true
}

var sentenceEnd = regexp.MustCompile(`[.!?](\s|$)`)

// Lead is a long text's first sentence, clipped to ShortLimit characters at a word with an
// ellipsis when the sentence is longer.
func Lead(long string) string {
	if match := sentenceEnd.FindStringIndex(long); match != nil {
		sentence := strings.TrimSpace(long[:match[0]+1])
		if len([]rune(sentence)) <= ShortLimit {
			return sentence
		}
		long = sentence
	}
	runes := []rune(long)
	if len(runes) <= ShortLimit {
		return long
	}
	clipped := string(runes[:ShortLimit-1])
	if cut := strings.LastIndex(clipped, " "); cut > ShortLimit/2 {
		clipped = clipped[:cut]
	}
	return strings.TrimRight(clipped, " ,;:") + "…"
}

// Placeholder tells whether alt is an alt the annotated review copy wrote for the author to replace.
func Placeholder(alt string) bool {
	return strings.HasPrefix(alt, "TODO:") || strings.HasPrefix(alt, "DRAFT:")
}

// Normalize is a text as one line: runs of white space as one space.
func Normalize(value string) string {
	return figdesc.Normalize(value)
}
