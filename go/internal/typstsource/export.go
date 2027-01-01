package typstsource

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/typstsource/bibliography"
	"github.com/sarielhp/relatex/internal/typstsource/blocks"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/footnotes"
	"github.com/sarielhp/relatex/internal/typstsource/front"
	"github.com/sarielhp/relatex/internal/typstsource/inks"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	"github.com/sarielhp/relatex/internal/typstsource/onecolumn"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
	"github.com/sarielhp/relatex/internal/typstsource/theorems"
	"github.com/sarielhp/relatex/internal/typstsource/typstfloats"
	"github.com/sarielhp/relatex/internal/typstsource/typstheadings"
	"github.com/sarielhp/relatex/internal/typstsource/typstinline"
)

// unnamedLabel stands in the writer for the label \label{} sets (the model keeps it under "").
const unnamedLabel = "\x00"

// The layout of the export (decision 063, amendment 2026-11-15): main.typ, references.bib and chapters/ beside
// figs/ and prefix.typ; support/ exists only for a styled bibliography.
const (
	preambleFile   = "prefix.typ"
	resetStateName = "ltd-reset"
	// header opens main.typ: how it was made and compiled, then relatex's helpers and rules.
	header = "// Converted from LaTeX by relatex. Compile with:\n//\n" + ownFontsCommand + "\n" +
		"#import \"" + preambleFile + "\": *\n#show: relatex-setup"
)

// Report is the writer's summary for one Typst export.
type Report struct {
	Labels               int64
	FrozenReferences     int64
	UnexpressedCitations int64
	Losses               int64
	CollapsedDisplays    int64
	AnchorLabels         []string
	TitleBars            []string // the images of title bars left out (theorems.TitleBars)
	Bibliography         *bibliography.BibReport
	HeadsLeftOut         *pagesetup.HeadsLeftOut // the heads and feet of LaTeX's pages that Typst does not print
	OneColumn            *onecolumn.Choice       // set for a two-column paper the export sets in one (decision 211)
	SystemFont           SystemCharacters        // what Typst's own fonts cannot print
}

// Loss is one formula the writer could not express in Typst math.
// Loss is one thing the export could not express (core.Loss).
type Loss = core.Loss

type languageData struct {
	present bool
	tag     string
	source  string
}

// firstPageWords: page 1's layout words, when the layout record carries them (the same first
// part derivePageSetup reads); nil when it does not, and the front matter then keeps its
// layout-free reading (frontgrid.go).
func firstPageWords(data pagesetup.LayoutData) []pagesetup.LayoutWord {
	if len(data.First) > 0 {
		return data.First[0].Words
	}
	return nil
}

// WriteTyped writes a Typst project from a typed paperdoc.Document and returns the typed report and losses.
func WriteTyped(document *paperdoc.Document, directory, root string, bib *bibliography.Bibliography) (Report, []Loss) {
	return writeTyped(document, nil, nil, directory, root, bib)
}

func writeTyped(document *paperdoc.Document, layout map[string]any, printed *pagesetup.PrintedPages, directory, root string, bib *bibliography.Bibliography) (Report, []Loss) {
	preamble, err := os.ReadFile(filepath.Join(root, "lib", "relatex", "typst_source_preamble.typ"))
	if err != nil {
		stagefail.Fail("%v", err)
	}
	data := pagesetup.LayoutPages(layout)
	data.Printed = printed
	// The Ctx renders every node through the driver, its Renderer (decision 204).
	host := driver{}
	facts := core.DocFacts{Document: document, Nodes: document.Nodes, Directory: directory, Root: root, FirstWords: firstPageWords(data)}
	ctx := core.New(facts, host)
	ctx.Page = pagesetup.DerivePageSetup(document, data)
	ctx.Page.Printed = printed
	ctx.Page.Ink = inks.Usual(document)
	installUnits(ctx)
	indexDocument(ctx)
	chapters := hasChapters(ctx)
	if !chapters {
		ctx.Page.Tail = onecolumn.FindTail(ctx)
	}
	choice, narrowed := onecolumn.Choose(ctx)
	if narrowed {
		ctx.Page = choice.Apply(ctx.Page)
		ctx.Page.Note = choice.String()
	}
	if mkdirErr := os.MkdirAll(directory, 0o755); mkdirErr != nil {
		stagefail.Fail("%v", mkdirErr)
	}
	bibReport := bibliography.StyleBibliography(ctx, bib)
	system := writeSources(ctx, directory, chapters)
	markup.WriteFile(filepath.Join(directory, preambleFile), ctx.Page.RoomIn(string(preamble)))
	report := buildReport(ctx)
	report.SystemFont = system
	if narrowed {
		report.OneColumn = &choice
	}
	if bibReport != nil {
		report.Bibliography = bibReport
	}
	return report, ctx.Losses.All()
}

// writeSources writes main.typ and a book's chapters, and gives the characters that Typst's own fonts cannot print.
func writeSources(ctx *core.Ctx, directory string, chapters bool) SystemCharacters {
	var main string
	var files []bookFile
	if chapters {
		main, files = renderBook(ctx)
	} else {
		main = render(ctx)
	}
	sources := []string{main}
	for _, file := range files {
		markup.WriteFile(filepath.Join(directory, file.path), file.content)
		sources = append(sources, file.content)
	}
	system := systemCharacters(ctx.Doc.Root, sources...)
	markup.WriteFile(filepath.Join(directory, "main.typ"), system.withSystemFonts(main))
	return system
}

// render is TypstSourceExport#render: main.typ as a string; images are written into the
// directory as they are met. The first pass learns what references need (where each label
// landed, the numbers they print).
func render(ctx *core.Ctx) string {
	if err := os.MkdirAll(ctx.Doc.Directory, 0o755); err != nil {
		stagefail.Fail("%v", err)
	}
	ctx.Labels.BeginRender()
	ctx.Assets.Reset()
	var output string
	for range 2 {
		ctx.Labels.BeginPass()
		output = renderDocument(ctx)
	}
	return output
}

func buildReport(ctx *core.Ctx) Report {
	return Report{
		Labels:               int64(ctx.Labels.Count()),
		FrozenReferences:     int64(ctx.Losses.Frozen()),
		UnexpressedCitations: int64(ctx.Losses.Unexpressed()),
		Losses:               int64(len(ctx.Losses.All())),
		CollapsedDisplays:    int64(ctx.Losses.Collapsed()),
		AnchorLabels:         anchorLabels(ctx),
		TitleBars:            theorems.TitleBars(ctx),
		HeadsLeftOut:         ctx.Page.LeftOut(),
	}
}

// anchorLabels: the labels placed as link targets only (their LaTeX number is not the one their
// element prints), sorted. The Typst acceptance probes every other placed label's number
// (decision 154); these print LaTeX's number through their references instead.
func anchorLabels(ctx *core.Ctx) []string {
	names := []string{}
	for name, placement := range ctx.Labels.Placements() {
		if placement == markup.Anchor {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

// ---- indexes built once ----

func indexDocument(ctx *core.Ctx) {
	ctx.Labels.Reset()
	used := map[string]bool{}
	names := []string{}
	for name := range ctx.Doc.Document.Labels {
		// Package-internal labels (thm-restate's thmt@@name) are no author's.
		if !strings.Contains(name, "@@") {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		target := ctx.Doc.Document.Labels[name].Target
		if name == "" {
			// \label{} names a label of no characters; "" means no label everywhere else.
			name = unnamedLabel
		}
		ctx.Labels.Define(name, unique(strtext.LabelName(name), used))
		ctx.Labels.Target(target, name)
	}
	indexCitations(ctx, used)
	ids := ctx.SortedIDs()
	for _, id := range ids {
		node := ctx.Node(id)
		node.Content = markup.FoldFrames(node.Content)
	}
	ctx.Parents = core.IndexTree(ids, func(id string) []string { return ctx.Node(id).Children })
	indexTags(ctx)
	blocks.IndexPictures(ctx)
	footnotes.PlaceCalls(ctx)
	footnotes.PlaceMarginNotes(ctx)
	front.IndexFrontmatter(ctx, decodeFrontmatter(ctx.Doc.Document))
}

// indexCitations: a merged REVTeX item holds several keys: the first labels the item, the
// others are anchors.
func indexCitations(ctx *core.Ctx, used map[string]bool) {
	ctx.Citations = decodeCitations(ctx.Doc.Document)
	for _, entry := range ctx.Citations.Entries() {
		if entry.FirstBlock == "" {
			continue
		}
		if ctx.Citations.Cited(entry) {
			ctx.Labels.Define(core.CitationLabel(entry.Key), unique(strtext.LabelName(entry.Key), used))
		}
	}
}

func unique(name string, used map[string]bool) string {
	candidate := name
	for suffix := 2; used[candidate]; suffix++ {
		candidate = fmt.Sprintf("%s-%d", name, suffix)
	}
	used[candidate] = true
	return candidate
}

// indexTags: a display's printed tag may be a paragraph of its own beside it: same equation
// entity.
func indexTags(ctx *core.Ctx) {
	ctx.Tags.Reset()
	ctx.ResetConsumed()
	for _, id := range ctx.SortedIDs() {
		groups := map[string][]*paperdoc.Node{}
		order := []string{}
		for _, child := range ctx.Node(id).Children {
			node := ctx.Node(child)
			entity, ok := markup.SemanticsEntity(node.Semantics)
			if !ok {
				continue
			}
			if _, seen := groups[entity]; !seen {
				order = append(order, entity)
			}
			groups[entity] = append(groups[entity], node)
		}
		for _, key := range order {
			tagGroup(ctx, groups[key])
		}
	}
}

func tagGroup(ctx *core.Ctx, group []*paperdoc.Node) {
	index := slices.IndexFunc(group, func(child *paperdoc.Node) bool { return child.Type == "display_math" })
	if index < 0 {
		return
	}
	display := group[index].ID
	for _, child := range group {
		if child.Type != "paragraph" {
			continue
		}
		if tag, ok := ctx.TagText(child.Content); ok {
			ctx.Consume(child.ID)
			ctx.Tags.Add(display, tag, child.Content, ctx.Labels.Of(child.ID))
		}
	}
}

// mathText: a formula as the characters it prints: \tag{$\ast$} prints (∗).

// installUnits puts the units with their own pass state on the Ctx (floats, theorems, headings), before the first pass.
func installUnits(ctx *core.Ctx) {
	ctx.Math.Pictures.Markup = func(span *paperdoc.Span) string { return typstinline.InlineImage(ctx, span) }
	typstfloats.Install(ctx)
	theorems.Install(ctx)
	typstheadings.Install(ctx)
}
