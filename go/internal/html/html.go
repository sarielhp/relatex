// Package html is the Go port of relatex's HTML reading copy: HTML and PaperHTML, with
// PaperTableHTML, PaperImages and the presentation side of RichTableLayout, TableSections
// and ClassicTableProjection. A reading aid, with its incomplete qualification visible in
// the artifact.
package html

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/contrast"
	"github.com/sarielhp/relatex/internal/figures"
	"github.com/sarielhp/relatex/internal/frontpage"
	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/mathexport"
	"github.com/sarielhp/relatex/internal/mathintent"
	"github.com/sarielhp/relatex/internal/mathml"
	"github.com/sarielhp/relatex/internal/paintmodel"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/roles"
	"github.com/sarielhp/relatex/internal/stylemodel"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

// pageStyle is the reading page's stylesheet: the theme of the reader's system (prefers-color-scheme,
// dark when it states none) unless data-theme="light" or "dark" chooses one (the toggle in
// preview.js, or a reader's own choice), both from one set of custom properties.
var pageStyle = `:root { ` + darkTheme + ` font-family: Georgia, serif; color: var(--ink); background: var(--bg); }
:root[data-theme="light"] { ` + lightTheme + ` }
@media (prefers-color-scheme: light) { :root:not([data-theme="dark"]) { ` + lightTheme + ` } }
body { max-width: 50rem; margin: 1rem auto; padding: 0 1rem 2rem; line-height: 1.65; }
.page-links { font-family: system-ui, sans-serif; font-size: .9rem; color: var(--muted); margin: 0 0 1rem; }
.print-notices { font-size: .8rem; color: var(--muted); margin: 0 0 1rem; }
.print-notices p { margin: .15rem 0; }
.print-notices img { vertical-align: middle; }
.print-foot { margin-top: 2rem; border-top: 1px solid var(--rule); padding-top: .5rem; }
nav { font-family: system-ui, sans-serif; border-top: 1px solid var(--rule); margin-top: 2.5rem; padding-top: 1rem; }
nav h2 { font-size: 1.1rem; margin: 0 0 .5rem; }
nav ol { list-style: none; margin: 0; padding: 0; }
` + "nav ol ol { padding-left: 1.5rem; }\n" + //nolint:dupword // CSS descendant selector for nested ordered lists in nav.
	`nav li { margin: .25rem 0; }
nav sub, nav sup { font-size: .75em; line-height: 0; }
dl.description_list, dl.description_list > .list_item { list-style: none; }
dd.description-body { margin: 0; }
` + listCSS + `a { color: var(--link); text-underline-offset: .2em; }
h1.title { font-size: 1.85rem; font-weight: 700; line-height: 1.25; margin: 1rem 0; white-space: pre-wrap; }
h2, h3, h4, h5, h6 { line-height: 1.3; margin: 2rem 0 .83em; }
h2 { font-size: 1.45rem; }
h3 { font-size: 1.25rem; }
h4 { font-size: 1.1rem; }
h5, h6 { font-size: 1rem; }
.title-line:not([data-align]) { text-align: center; }
` + titleLineCSS + `th { font-weight: inherit; }
.skip-link { position: absolute; left: .5rem; top: -10rem; z-index: 4; font: .9rem system-ui, sans-serif; color: var(--link); background: var(--card); border: 1px solid var(--rule); border-radius: .3rem; padding: .4rem .8rem; }
.skip-link:focus { top: .5rem; }
p { margin: 1rem 0; white-space: pre-wrap; }
p[data-close] { margin-top: -1rem; }
div.paragraph:has(> .table-scroll) + div.paragraph:has(> .table-scroll):not(figure *, .box-row > *) { margin-top: 1rem; }
p[data-large] { line-height: 1.3; }
p[data-toc-entry] { margin: .3rem 0; }
p[data-toc-entry="1"] { margin-inline-start: 1.5rem; }
p[data-toc-entry="2"] { margin-inline-start: 3rem; }
p[data-toc-entry="3"], p[data-toc-entry="4"], p[data-toc-entry="5"], p[data-toc-entry="6"] { margin-inline-start: 4.5rem; }
.theorem, .proof { margin: 1.25rem 0; padding: .6rem 1rem; border-left: .4rem solid var(--theorem); background: var(--theorem-bg); border-radius: 0 .3rem .3rem 0; }
.proof { display: flow-root; border-left-color: var(--proof); background: var(--proof-bg); }
.theorem > :first-child, .proof > :first-child, .framed > :first-child { margin-top: 0; }
.theorem > :first-child, .theorem > [role="doc-pagebreak"]:first-child + *, .proof > :first-child, .proof > [role="doc-pagebreak"]:first-child + *, .framed > :first-child, .framed > [role="doc-pagebreak"]:first-child + * { margin-top: 0; }
.theorem > :last-child, .proof > :last-child, .framed > :last-child { margin-bottom: 0; }
.framed { margin: 1.25rem 0; padding: .6rem 1rem; border: 1px solid var(--rule); border-radius: .3rem; }
.framed > p:has(> [data-line-break]:last-child) { margin-bottom: 0; }
.framed > p:has(> [data-line-break]:last-child) + p { margin-top: 0; }
.proof [data-name="qed_open_square"], .proof [data-name="qed"] { float: right; margin-left: 1rem; font-size: 1.15em; }
` + openBoxCSS + `[data-align="center"] { text-align: center; }
[data-align="right"] { text-align: right; }
[data-align="center"] > table, [data-align="center"] > .table-scroll > table { margin-left: auto; margin-right: auto; }
[data-align="right"] > table, [data-align="right"] > .table-scroll > table { margin-left: auto; }
` + authorBoxCSS + programCSS + tabCSS + acrossRuleCSS + panelCSS + framedWordsCSS + `[data-frame-hidden] { visibility: hidden; }
[data-frame] { margin-block: 0; padding: 0 3pt; border: 0 solid currentColor; border-width: 0 .4pt; }
[data-frame="first"] { border-top-width: .4pt; }
[data-frame="last"] { border-bottom-width: .4pt; }
[data-frame^="box"], [data-frame="shadow"] { position: relative; overflow: hidden; margin-block: .6em; border-width: .4pt; width: fit-content; max-width: 100%; box-sizing: border-box; }
[data-frame="box-wide"] { width: auto; }
` + framedPictureCSS + `[data-frame="shadow"] { box-shadow: 4pt 4pt 0 currentColor; margin-right: 4pt; }
[data-frame^="box"] [data-frame-hidden], [data-frame="shadow"] [data-frame-hidden] { position: absolute !important; top: 0; left: 0; }
.table-scroll { overflow-x: auto; max-width: 100%; padding-block: .25rem; }
.table_float + .table_float, .table_float + .figure_float, .table_float + hr + .table_float, .table_float + hr + .figure_float, .figure_float + .table_float, .figure_float + .figure_float, .figure_float + hr + .table_float, .figure_float + hr + .figure_float { padding-top: 1.25rem; }
td .table-scroll { overflow-x: visible; max-width: none; }
[data-area-fill] { color: var(--area-dark); }
:root[data-theme="light"] [data-area-fill] { color: var(--area-light); }
@media (prefers-color-scheme: light) { :root:not([data-theme="dark"]) [data-area-fill] { color: var(--area-light); } }
@media print { [data-area-fill] { color: var(--area-light); } }
.display_math { margin: 1rem 0; overflow-x: auto; max-width: 100%; padding: .75rem .25rem; }
/* The text box of the sign under a formula reaches below its ink and would let the display scroll up and down. */
munder[accentunder="true"] > mo:last-child { line-height: 0; }
/* A browser gives a delimiter set to a size a wide box and draws the sign in its middle; it belongs in the middle of TeX's box. */
mpadded:has(> mpadded > mrow > mo[minsize]) { transform: translateX(50%); }
mpadded > mpadded > mrow:has(> mo[minsize]) { transform: translateX(-50%); }
/* A raised number on an empty base before letters keeps TeX's wider small-size digit width on its boxes; fit it to the browser's digits. */
msubsup:has(> mrow:empty):has(> mspace:nth-child(2)):has(> mpadded > mpadded > mrow > mstyle > mn:only-child):has(+ mi, + mtext, + mrow > mi:first-child, + mrow > mtext:first-child) > mspace:nth-child(2) { width: 0; }
msubsup:has(> mrow:empty):has(> mspace:nth-child(2)):has(> mpadded > mpadded > mrow > mstyle > mn:only-child):has(+ mi, + mtext, + mrow > mi:first-child, + mrow > mtext:first-child) > mpadded, msubsup:has(> mrow:empty):has(> mspace:nth-child(2)):has(> mpadded > mpadded > mrow > mstyle > mn:only-child):has(+ mi, + mtext, + mrow > mi:first-child, + mrow > mtext:first-child) > mpadded > mpadded { width: max-content; }
.display_math:has(> [data-kind="text"]) > [data-kind="math"] { display: inline-block; width: calc(100% - 5rem); min-width: min-content; text-align: center; }
.display_math > [data-kind="text"] { display: inline-block; }
/* The number of a formula that fills the line goes below it, at the right as in TeX. */
.display_math:has(> [data-kind="text"]) { text-align: right; }
.display_math:has(> [data-kind="text"]:first-child + [data-kind="math"]:last-child) { text-align: left; }
/* The links below a formula that names other equations do not take its number down with them. */
.display_math:has(> [data-kind="math"] > a[data-math-reference]) > [data-kind] { vertical-align: top; }
/* A remark of several pieces behind a formula is no number: it follows the formula on its line. */
.display_math:has(> [data-kind="text"] + [data-kind="text"]:not([data-line-break])) { text-align: center; }
.display_math:has(> [data-kind="text"] + [data-kind="text"]:not([data-line-break])) > [data-kind="math"] { width: auto; }
.display_math:has(> [data-kind="math"] > math:not([display="block"])) { display: flex; align-items: center; }
.display_math:has(> [data-kind="math"] > math:not([display="block"])) > [data-kind] { width: auto; flex: none; }
.display_math:has(> [data-kind="math"] > math:not([display="block"])) > [data-kind="math"]:has(> math[display="block"]) { flex: 1; }
` + alignedCSS + displayNotesCSS + struckFormulaCSS + linkedFormulaCSS + proofQEDCSS + flushRightCSS + gridCSS + cellCSS + rowLineCSS + standingOutCSS + mathexport.SignRoomStyle + `
math { font-family: ` + mathexport.MathFontFamily + `; }
mpadded { white-space: nowrap; }
a[data-math-reference] { display: inline-block; white-space: nowrap; min-height: 1.5rem; margin-inline-start: .5em; padding: .125em .375em; }
a[data-math-reference]::before { content: "↗ "; content: "↗ " / ""; }
a[data-math-reference="short"] { display: inline; margin-inline-start: .2em; padding: .3em 0; }
a[data-math-reference="short"] + a[data-math-reference="short"] { margin-inline-start: .55em; }
a[data-math-reference="short"]::before { content: "↗"; content: "↗" / ""; }
/* The link below a displayed formula stands for the one printed in it: with a pointer it is shown when the pointer is on the formula, or the
   link has the focus; without one it is always there. */
@media (hover: hover) {
.display_math:has(a[data-math-reference=""]) { position: relative; }
.display_math a[data-math-reference=""] { position: absolute; left: 0; bottom: 0; background: var(--bg); opacity: 0; }
.display_math a[data-math-reference=""]:nth-of-type(2) { bottom: 1.75rem; }
.display_math a[data-math-reference=""]:nth-of-type(3) { bottom: 3.5rem; }
.display_math a[data-math-reference=""]:nth-of-type(4) { bottom: 5.25rem; }
.display_math a[data-math-reference=""]:nth-of-type(5) { bottom: 7rem; }
.display_math a[data-math-reference=""]:nth-of-type(n+6) { bottom: 8.75rem; }
.display_math:hover a[data-math-reference], .display_math a[data-math-reference]:focus { opacity: 1; }
}
@media print { a[data-math-reference], a[data-math-reference="short"] { display: none; } }
` + joinCSS + wideDisplayCSS + wideFormulaCSS + mathexport.LineBreakCSS + mathexport.RuleGroupCSS + `img, svg[data-kind="image"] { background: var(--figure-bg); max-width: 100%; }
/* Fixed TeX cells can be narrower than their figures. The enclosing table scrolls as a unit. */
[data-cell-content] img[data-kind="image"], [data-cell-content] svg[data-kind="image"] { max-width: none; }
@media (max-width: 720px) { img, svg[data-kind="image"] { height: auto !important; } }
svg[data-kind="image"] { font-style: normal; font-weight: normal; font-variant: normal; font-stretch: normal; letter-spacing: normal; word-spacing: normal; text-transform: none; text-decoration: none; }
@keyframes target-fade { 0%, 60% { background: var(--target); } 100% { background: transparent; } }
:target { animation: target-fade 12s ease-out forwards; scroll-margin-top: 2rem; }
.preview-card { box-sizing: border-box; position: absolute; z-index: 2; max-width: min(60ch, 100vw - 1rem); max-height: 45vh; overflow: auto; padding: .5rem .75rem; background: var(--card); color: var(--ink); border: 1px solid var(--rule); border-radius: .4rem; box-shadow: 0 .3rem 1rem rgba(0, 0, 0, .35); }
a[data-kind="note_reference"] { vertical-align: .4rem; line-height: 0; }
[data-note-backref], [data-citation-backref] { display: inline-block; min-width: 24px; min-height: 24px; text-align: center; }
[data-citation-backlinks] { margin-inline-start: .4em; text-indent: 0; }
[data-note-position]::after { content: " " attr(data-note-position); }
[data-note-position] { margin-inline-end: .5rem; }
` + noteCSS + raisedMarkCSS + markApartCSS + `.long-description { margin: .25rem 0 .75rem; font-size: .9em; }
.long-description summary { min-height: 24px; color: var(--muted); cursor: pointer; }
.long-description p, .figure-details { margin: .25rem 0 0; }
.preview-card[hidden] { display: none; }
.preview-card > :first-child { margin-top: 0; }
.preview-card > :last-child { margin-bottom: 0; }
.theme-toggle { display: block; margin: .5rem 0 .5rem auto; min-height: 24px; max-width: 100%; font: .8rem system-ui, sans-serif; color: var(--muted); background: var(--card); border: 1px solid var(--rule); border-radius: 1rem; padding: .2rem .7rem; cursor: pointer; }
@media (max-width: 600px) { body { margin-top: .5rem; padding: 0 .75rem 2rem; overflow-wrap: break-word; } blockquote { margin-inline: 1.5rem; } ` + reflowCSS + ` }
@media print { :root, :root[data-theme="dark"], :root[data-theme="light"] { ` + lightTheme + ` background: #fff; color: #000; } body { max-width: none; margin: 0; padding: 0; } .skip-link, .theme-toggle, .preview-card, .split-nav { display: none !important; } :target { animation: none; } a { color: inherit; text-decoration: none; } }
` + codeCSS + visualStyle

// textPaintColor is PDFTextPaint::COLOR.
const textPaintColor = "rgb(0, 0, 0)"

var floatTypes = []string{"figure_float", "table_float", "float_caption"}

// textDecorationLines is the CSS text-decoration line of each text decoration (decision 134).
var textDecorationLines = map[string]string{"underline": "underline", "strike": "line-through"}

// Paper renders one paper document (PaperHTML).
type Paper struct {
	doc         *paperdoc.Document
	raw         map[string]any
	rawNodes    map[string]any
	descriptors []map[string]any
	described   bool
	spanLinks   map[*paperdoc.Span][]map[string]any
	keyLinks    map[string][]map[string]any // the same links by their span's external link key
	figures     map[string]string
	base        int64      // the body text size in scaled points; text runs are sized relative to it
	root        string     // the repository root: where the accent font's license and file are read
	inCell      bool       // inside a table cell, whose images scale with the table (boxLength)
	inHead      bool       // inside a head of a table, which a screen reader says again at each cell under it (labelledName)
	classicCell bool       // inside a classic cell, whose own font size keeps its runs' body defaults explicit
	pixelTables bool       // tables keep their TeX lengths in CSS pixels (PixelTables)
	nestedRules outerRules // the outer rules of the tables rendered so far in the table around them
	// figureFile names an image's file in another output's folder (FigureFiles); nil on the page.
	figureFile func(*paperdoc.Span) string
	// smallRasters holds downscaled 1x PNG copies for bitmaps shown well below their pixel size.
	smallRasters *smallRasterPlan
	// inlineCaptions are the captions written as div because they sit between their float's blocks.
	inlineCaptions map[string]bool
	// tableNames are the captions that name the tables their float holds, by table_grid id
	// (a11y-804).
	tableNames map[string]string
	// caption supplies a fallback label for an undescribed image in the current group.
	caption *paperdoc.Node
	// panels are the undescribed images of the float being written that share it with other images, by span (htmlkit.FloatPanels); nil outside such floats.
	panels map[*paperdoc.Span]htmlkit.Panel
	// captured are the pictures of the float being written that share a cell of the grid with the words after them.
	captured map[string]bool
	// pictureRoom maps image span ids to inline spacing styles for a paragraph row with unequal gaps.
	pictureRoom map[string]string
	// declaredInks are the inks the page declares as custom properties (inkColor), computed once.
	declaredInks map[string]bool
	// hiddenInks are the inks the author hid (contrast.HiddenOf), computed once; fill is the
	// author's fill behind the span being written (contrast.BehindSpans), "" on the page.
	hiddenInks map[string]bool
	fill       string
	// cellFill is the colortbl fill of the table cell being written (contrast.CellFillOf), or of the
	// cell around its table; "" outside filled cells.
	cellFill string
	// cellBox is the box that holds the whole content of the filled cell being written, and tableBoxes are those of the table
	// being written, by cell id (contrast.CellBoxesOf).
	cellBox    string
	tableBoxes map[string]string
	// flowing is whether the table being written takes the width of the page (flowtable.go).
	flowing bool
	// repeatCopy is set while a rich table row a later page sets again (a longtable head or foot,
	// a display row's occurrence past the first) is written: its formulas carry no ids, so each
	// anchor is on the page once, at the row's first print.
	repeatCopy  bool
	rowPrint    tablemodel.RowPrint // the print of a repeated row being rendered
	imageCopies map[string]int      // repeated row images, by the original anchor
	// headerFormulaNames is set while a mixed (non-formula-only) table header cell is written so each
	// unlinked formula can carry a clipped text name in reading order for table-header announcements.
	headerFormulaNames bool
	headerFormulaWords bool // the formulas of that header are named in English words
	// headerFormulaSpaces tells which formulas of that header's cell are written with white space before and after.
	headerFormulaSpaces map[string]besideSpace
	// citedTexts are the citations TeX made no link of, by the span that prints them, read once.
	citedTexts map[*paperdoc.Span][]textCitation
	// eqLines are the rows of the equations set over several (equationLines), read once.
	eqLines map[string]equationLine
	// rowWidths are the common widths of the rows of the equations set over several (alignedRows), read once.
	rowWidths map[string]rowWidths
	// formulaPics maps drawings inside formulas to their MathML picture slots (formulapictures.go).
	formulaPics *formulaPictureIndex
	// displayRows marks consecutive display_math blocks of one equation entity ("first", "middle", "last"), read once.
	displayRows map[string]string
	// programLevels are the levels a listener hears before lines of algorithms (programLevel), read once.
	programLevels map[string]map[int]int
	// programSizes are the sizes of the words of algorithms (programSize), read once.
	programSizes map[string]int64
	// bullets are the formulas that are the bullets of a list (bulletLabels).
	bullets map[string]bool
	// backdrops are the fills the PDF paints behind faint text (contrast.Backdrops, decision 113),
	// read once.
	backdrops *contrast.Backdrops
	// grounds say which spans carry the fill of the rule they stand on; ownGrounds reads them once.
	grounds *contrast.Grounds
	// indexes is the linked index (decision 084), planned once.
	indexes *indexPlan
	// longDescriptions are the disclosures of the described images written since the block being
	// rendered began; the block's markup is followed by them (decision 110).
	longDescriptions []*paperdoc.Span
	// headingDepths are the sections around each heading, and title the title's paragraphs
	// (decision 088), both read once.
	headingDepths map[string]int
	abstractHead  *frontpage.AbstractWord // the word over the abstract, found once (abstractword.go)
	handLevels    map[string]int          // the lines set by hand as headings
	title         []string
	// titleNamed: the document names the title's blocks.
	titleNamed bool
	// titleInferred: the title is set by hand, and the page shows it as the document does (handtitle.go).
	titleInferred bool
	// focusTargets are verified label destinations and linked bibliography entries.
	focusTargets map[string]bool
	// citedBlocks are the entry blocks the citation links target, by link id, read once.
	citedBlocks map[string]string
	// entryBlocks are the blocks citedBlocks names, read with it.
	entryBlocks map[string]bool
	// calledEntries is what each bibliography entry is called, by its id (entryCalls).
	calledEntries map[int64]string
	// entryEnds are the last paragraphs of the entries that have several, by their first (listedReferences).
	entryEnds map[string]string
	// tocEntries are the paragraphs of a printed contents list (tocentries.go), read once.
	tocEntries map[string]bool
	// tocCopies are the paragraphs of a printed contents list, copies of their headings (tocentries.go), read once.
	tocCopies  map[string]bool
	tocTargets map[string][]string
	tocLinks   map[string]string // the entries of the printed contents lists with their headings
	tocLevels  map[string]int
	// repeatedCitations are the citation links shown only in a repeated copy (tocentries.go), read once.
	repeatedCitations map[int64]bool
	// firstPieces are the spans that carry the citation links' anchor ids, by link id, read once.
	firstPieces map[int64]*paperdoc.Span
	// listItemKind / pendingListKind / inDescriptionItem place the first paragraph's label in the item margin.
	listItemKind      string
	pendingListKind   string
	inDescriptionItem bool
	// labelsNamed tells that the document names the labels of its items. itemLabel is the label of the item whose first block comes next, pendingLabel that of the block being written; term is the markup
	// of a description item's label, taken out of its first block (itemterms.go).
	labelsNamed             bool
	itemLabel, pendingLabel *paperdoc.ItemLabel
	term                    string
	// inCitationRun is set while the pieces of one citation link are written inside its <a>
	// (writeCitationRun); citationRuns once the page has such a run (withCitationRunCSS).
	inCitationRun, citationRuns bool
	// inReferenceRun and referenceRuns are the same for a reference link's run (referencerun.go).
	inReferenceRun, referenceRuns bool
	// inWebRun and webRuns are the same for a run of a link to the web (webrun.go).
	inWebRun, webRuns bool
	// trimmedLinks records whether any link on the page needs linkSpaceCSS (linkspace.go).
	trimmedLinks bool
	// frameCuts are the rule spans of a rule frame's paragraphs that its border replaces (ruleframe.go).
	frameCuts map[string]map[int]bool
	// framed are the frames of the listings, pieceMarks the blocks that hold pieces of one (codeframe.go).
	framed     map[string]*codeFrame
	pieceMarks map[string]string
	// printedContents is whether the paper prints its own table of contents (contents.go), read once.
	printedContents *bool
	// runin is the run-in title the next content list opens with (runin.go).
	runin runinTitle
	// bibliography is the bibliography's section (decision 095), found once.
	bibliography *string
	// bibRun is the bibliography's run of entries when no section holds it alone, found once
	// (decision 111); bibID is the wrapper's id.
	bibRun *bibliographyRun
	bibID  string
	// parents is the document's child -> parent map (reference names, decision 111), read once.
	refNames *htmlkit.ReferenceNames
	// previous is the text span just before the span being written in its content list; a
	// reference's name is omitted when the sentence already says its kind.
	previous string
	// sizeBeside is the size in sp of the text beside the formula being written, gridSize that of the text of the table or the algorithm around it
	// (mathsize.go); 0 for none.
	sizeBeside, gridSize int64
	// sizeIsSmaller: the formula being written has the smaller of the two sizes beside it (papersource/formulasize.go).
	sizeIsSmaller bool
	// spaceBeside is whether the text after the formula being written starts with a space (endroom.go).
	spaceBeside bool
	// markable is whether the formula being written can be a mark on textBeside, the text before it (raisedmarks.go).
	markable   bool
	textBeside string
	// macros are the paper's kept math macros, read once for the formulas' intent (decision 109).
	macros mathintent.Macros
	// sets are the letters the paper uses as sets.
	sets mathexport.PaperLetters
	// meanings are the document's exported model-drafted math meanings (decision 207).
	meanings mathexport.Meanings
	// accessible is an accessibility conversion (decision 112): only its page opens with
	// the status notice (decision 196, item 12, amendment of 2026-12-12).
	accessible bool
	// inHeading is true while rendering the spans of a heading or title h1, so body defaults are kept explicit.
	inHeading bool
	// inCaption is true while rendering the children of a float_caption.
	inCaption bool
	// inCode is true while rendering the lines of a code listing, which never use tabbing cell wrappers.
	inCode bool
	// inDisplay is set for the content of a display, whose number has a place of its own (joinRun.display).
	inDisplay bool
	// inProof is true while rendering the descendants of a proof block.
	inProof bool
	// qedFilled is true when the enclosing proof or theorem prints a filled rule QED mark.
	qedFilled bool
	// inFloat is set inside a figure_float; floatWidth is its recorded printed width in sp (0 if unknown),
	// and floatRuled records whether any descendant promoted a column-width across-rule.
	inFloat    bool
	floatWidth int64
	floatRuled bool
	// boxed are the widths of the rules of algorithms in a box (boxrules.go), nil before they are read.
	boxed []int64
	// dropCap is the dropped initial of the paragraph being written; dropCaps records if any appeared.
	dropCap  dropCap
	dropCaps bool
}

// New is PaperHTML.new(document): the document is validated.
func New(root string, document map[string]any) *Paper {
	return newPaper(root, paperdoc.FromMap(document), document)
}

// NewDocument is New on a typed paper document.
func NewDocument(root string, doc *paperdoc.Document) *Paper {
	return newPaper(root, doc, doc.Map())
}

func newPaper(root string, doc *paperdoc.Document, raw map[string]any) *Paper {
	paperdoc.Validate(raw, root)
	planned, _ := figures.Plan(root, raw)
	return &Paper{root: root, doc: doc, bullets: bulletLabels(doc), labelsNamed: paperdoc.NamesItemLabels(doc.Nodes), raw: raw, rawNodes: fetchMap(raw, "nodes"), figures: planned, nestedRules: outerRules{}, base: stylemodel.BaseSize(raw),
		macros: mathintent.MacrosOf(raw), meanings: mathexport.MeaningsOf(raw), sets: mathexport.PaperLettersOf(formulasOf(doc))}
}

// formulasOf are the document's formulas as MathML.
func formulasOf(doc *paperdoc.Document) []string {
	formulas := []string{}
	for _, node := range doc.Nodes {
		if node.MathML != nil {
			formulas = append(formulas, *node.MathML)
		}
	}
	return formulas
}

// Render is PaperHTML.new(document).render. root is the repository root, where the accent font is read.
func Render(document map[string]any, root string) string {
	return New(root, document).Render()
}

// RenderAccessible is Render for an accessibility conversion (decision 112) when accessible is set: the page
// opens with the skip link and the banner's status notice, which a standard conversion's page never carries
// (decision 196, item 12, amendment of 2026-12-12).
func RenderAccessible(document map[string]any, root string, accessible bool) string {
	p := New(root, document)
	p.accessible = accessible
	return p.Render()
}

// RenderDocument is Render on a typed paper document.
func RenderDocument(doc *paperdoc.Document, root string) string {
	return NewDocument(root, doc).Render()
}

// WriteImageFiles is WriteImageFilesDocument on a raw document map.
func WriteImageFiles(root string, document map[string]any, directory string) {
	writeImageFilesMap(root, document, directory)
}

// PixelTables makes the tables keep their TeX lengths in CSS pixels, as Markdown carries them
// (decision 076: the scale of 2026-12-21 is for HTML and EPUB).
func (p *Paper) PixelTables() *Paper {
	p.pixelTables = true
	return p
}

// FigureFiles makes the images name the files file gives instead of the page's figs/: a table another output
// borrows shows that output's own figures (decision 068: every output's folder is self-contained).
func (p *Paper) FigureFiles(file func(span *paperdoc.Span) string) *Paper {
	p.figureFile = file
	return p
}

// figurePath is where the image's file stands, relative to the text that shows it.
func (p *Paper) figurePath(span *paperdoc.Span) string {
	if p.figureFile != nil {
		return p.figureFile(span)
	}
	return htmlkit.FigurePathSpan(p.figures, p.doc, span)
}

// TableGridSpan is TableGridSpanTyped on a raw span map.
func (p *Paper) TableGridSpan(span map[string]any) string {
	return p.TableGridSpanTyped(paperdoc.SpanFromMap(span))
}

func (p *Paper) rawDoc() map[string]any {
	if p.raw == nil {
		if p.doc != nil {
			p.raw = p.doc.Map()
		} else {
			p.raw = map[string]any{}
		}
	}
	return p.raw
}

func (p *Paper) rawNodesMap() map[string]any {
	if p.rawNodes == nil {
		if p.doc != nil && p.doc.Nodes != nil {
			nodes := make(map[string]any, len(p.doc.Nodes))
			for id, node := range p.doc.Nodes {
				if node != nil {
					nodes[id] = node.Map()
				}
			}
			p.rawNodes = nodes
		} else {
			p.rawNodes = map[string]any{}
		}
	}
	return p.rawNodes
}

func (p *Paper) node(id string) *paperdoc.Node {
	if p.doc == nil {
		failLookup(rubyInspect(id))
	}
	node, ok := p.doc.Nodes[id]
	if !ok || node == nil {
		failLookup(rubyInspect(id))
	}
	return node
}

// previewScriptTag loads the reference previews from preview.js beside the page (WritePreviewScript):
// without the script the links stay plain links, as in the EPUB package.
const previewScriptTag = `<script src="preview.js" defer="defer"></script>`

// Render is PaperHTML#render.
func (p *Paper) Render() string {
	html := "<!DOCTYPE html>\n<html lang=\"" + htmlkit.Escape(htmlkit.DocumentLanguageOf(p.doc)) + "\"><head><meta charset=\"utf-8\"/>\n" +
		"<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\"/>\n" +
		"<meta http-equiv=\"Content-Security-Policy\" content=\"" + p.contentSecurityPolicy() + "\"/>\n" +
		"<title>" + htmlkit.FallbackTitle + "</title><style>" + p.stylesheet() + "</style>" +
		previewScriptTag + "</head>\n" +
		"<body>" + p.skipLink() + p.pageHeader() + p.contentsAtTop() + "<main id=\"" + htmlkit.MainID + "\" tabindex=\"-1\">" + p.RenderNode(p.doc.Root) +
		p.afterMainContent() + "</main>" + p.pageFooter() + p.contentsAtEnd() + "</body></html>\n"
	html = p.retargetRows(p.withFormulaPictureCSS(p.withCitationRunCSS(p.fillCitationBacklinks(html))))
	front, ok := p.doc.FrontmatterRecord()
	if !ok {
		// The page then takes the name the reading recorded (recordPageTitle), else the PDF's own title.
		name, _ := p.doc.TitleFallback()
		if name == "" && p.doc.Metadata != nil {
			name = p.doc.Metadata.PDFTitle
		}
		if folded := strings.Join(strings.Fields(name), " "); folded != "" {
			return strings.Replace(html, "<title>"+htmlkit.FallbackTitle+"</title>", "<title>"+htmlkit.Escape(folded)+"</title>", 1)
		}
		return html
	}
	metadata := authorMetaTags(fetch(front, "authors"))
	if abstract, has := front["abstract"].(string); has {
		metadata += "<meta name=\"description\" content=\"" + htmlkit.Escape(abstract) + "\"/>"
	}
	return strings.Replace(html, "<title>"+htmlkit.FallbackTitle+"</title>", "<title>"+htmlkit.Escape(fetchString(front, "title"))+"</title>"+metadata, 1)
}

const statusNotice = htmlkit.DiagnosticNotice

func authorMetaTags(raw any) string {
	authors, _ := raw.([]any)
	var builder strings.Builder
	for _, author := range authors {
		name := ""
		switch entry := author.(type) {
		case map[string]any:
			name, _ = entry["name"].(string)
		case string:
			name = entry
		}
		if normalized := strings.Join(strings.Fields(name), " "); normalized != "" {
			builder.WriteString("<meta name=\"author\" content=\"" + htmlkit.Escape(normalized) + "\"/>")
		}
	}
	return builder.String()
}

func (p *Paper) contentSecurityPolicy() string {
	// Images are files beside the page (figs/): its origin when served, file: when opened locally.
	policy := "default-src 'none'; img-src data: 'self' file:; style-src 'unsafe-inline'; script-src 'self' file:; base-uri 'none'; form-action 'none'"
	// Linked fonts sit next to the page: its origin when served, file: when opened locally.
	for _, font := range htmlkit.FontItemsOf(p.doc) {
		if truthy(font["file"]) {
			return policy + "; font-src data: 'self' file:;"
		}
	}
	if len(mathexport.PageFonts(p.rawDoc())) > 0 {
		return policy + "; font-src 'self' file:;"
	}
	return policy
}

func truthy(value any) bool { return value != nil && value != false }

func (p *Paper) stylesheet() string {
	return pageStyle + rowGapCSS(p.doc) + p.equationNumberCSS() + p.leftDisplaysCSS() + arrayColumnCSS(p.base) + p.blockCSS() + printedRuleStyle(p.doc) + p.boxRowCSS() + p.boxEndCSS() + inksCSS(p.doc) + htmlkit.SourceFontsCSSOf(p.doc) + mathexport.PageFontsCSS(p.rawDoc(), p.root) + textPaintCSS(p.doc, p.rawDoc()) + itemMarkerCSS(p.doc) + htmlkit.LinkCSS + mathml.SmallCapsCSS + formulaCSS(p.doc) + referenceHangCSS(p.doc) + p.wordFaceCSS() + p.handTitleCSS()
}

func textPaintCSS(doc *paperdoc.Document, raw map[string]any) string {
	if doc == nil || !truthy(doc.Extra["text_paint"]) {
		return ""
	}
	if err := paintmodel.ValidateText(raw); err != nil {
		panic(err)
	}
	return "main{color:var(--ink)}main a{color:inherit}"
}

func (p *Paper) afterMainContent() string {
	var builder strings.Builder
	for _, id := range p.doc.NoteOrder {
		builder.WriteString(p.RenderNode(id))
	}
	return builder.String()
}

func (p *Paper) children(node *paperdoc.Node) string {
	return p.captionedChildren(node, nil, nil)
}

func (p *Paper) captionedChildren(node *paperdoc.Node, captions, places map[string]string) string {
	first, last := p.bibliographyWithin(node)
	before, after := p.listedReferences(node)
	p.boxRows(node, before, after)
	var builder strings.Builder
	p.codeFrames()
	frames := p.ruleFrames(node.Children)
	sides := frameSides(frames)
	outerListKind := p.listItemKind
	var panel panelRun
	for index := 0; index < len(node.Children); index++ {
		child := node.Children[index]
		builder.WriteString(p.stepPanel(&panel, node.Children, index, first <= index && index <= last))
		if index == first {
			builder.WriteString(p.bibliographyOpen())
		}
		builder.WriteString(before[index])
		if captions != nil {
			p.caption = p.doc.Nodes[captions[child]]
		}
		p.listItemKind, p.itemLabel = p.childListKind(node, index, before[index])
		rendered := p.panelTitle(markFrameSide(framedPicture(p.RenderNode(child), frames[index]), sides[index]), child)
		p.listItemKind, p.itemLabel = outerListKind, nil
		if p.inProof && after[index] == "" && sides[index] == "" && index+1 < len(node.Children) &&
			before[index+1] == "" && sides[index+1] == "" && p.node(child).Type == "display_math" {
			if qedKind := qedTrailingKindFor(p.node(child), p.node(node.Children[index+1])); qedKind != "" {
				qedHTML := p.RenderNode(node.Children[index+1])
				displayOut, qedOut := markQEDPair(rendered, qedHTML, qedKind)
				builder.WriteString(placedInGrid(displayOut, places[child]))
				builder.WriteString(qedOut)
				builder.WriteString(after[index+1])
				if index+1 == last {
					builder.WriteString("</div>")
				}
				index++
				continue
			}
		}
		if p.inProof && qedTrailingKind(p.node(child)) == "mark" {
			rendered = addOpeningAttr(rendered, "<p ", "data-qed-alone")
		}
		builder.WriteString(placedInGrid(rendered, places[child]))
		builder.WriteString(after[index])
		if index == last {
			builder.WriteString("</div>")
		}
	}
	builder.WriteString(p.stepPanel(&panel, node.Children, len(node.Children), false))
	return builder.String()
}

var listTags = map[string]string{"unordered_list": "ul", "ordered_list": "ol", "list_item": "li"}

// RenderNode is PaperHTML#render_node: the node's markup, followed by the long descriptions of
// the images it holds that no block inside it placed (decision 110).
func (p *Paper) RenderNode(identifier string) string {
	if lines := p.handTitleLines(); len(lines) > 1 && slices.Contains(lines, identifier) {
		return p.handTitleHeading(lines, identifier)
	}
	return p.nodeWithAttachments(identifier)
}

func (p *Paper) nodeWithAttachments(identifier string) string {
	return p.withLongDescriptions(func() string { return p.renderNode(identifier) }) + printedRuleHTML(p.node(identifier).RuleAfter)
}

func (p *Paper) renderNode(identifier string) string {
	node := p.node(identifier)
	kind := node.Type
	if slices.Contains(floatTypes, kind) {
		return p.floatNode(node)
	}
	if kind == "description_list" {
		outerDesc := p.inDescriptionItem
		p.inDescriptionItem = false
		body := p.descriptionItems(node)
		p.inDescriptionItem = outerDesc
		return "<dl id=\"" + htmlkit.Escape(identifier) + "\" data-structure=\"description_list\" class=\"description_list\"" +
			listStyle(node) + ">" + body + "</dl>"
	}
	if tag, ok := listTags[kind]; ok {
		outerDesc := p.inDescriptionItem
		if kind != "list_item" {
			p.inDescriptionItem = false
		}
		body := p.children(node)
		p.inDescriptionItem = outerDesc
		return "<" + tag + " id=\"" + htmlkit.Escape(identifier) + "\" data-structure=\"" + kind + "\" class=\"" + kind +
			"\"" + listStyle(node) + ">" + body + "</" + tag + ">"
	}
	if kind == "document_page_total" {
		count := toS(mustInt(node.Count, "count"))
		value := count
		if len(node.Content) > 0 {
			value = p.spans(node.Content)
		}
		return "<aside id=\"" + htmlkit.Escape(identifier) + "\" data-document-page-total=\"" + count +
			"\" data-source-label=\"TotPages\" data-pdf-sha256=\"" + htmlkit.Escape(mustString(node.PDFSHA256, "pdf_sha256")) +
			"\" data-source-anchor=\"" + htmlkit.Escape(mustString(node.Anchor, "anchor")) + "\">Source PDF: " + value + " pages.</aside>"
	}
	if slices.ContainsFunc(node.Content, func(span *paperdoc.Span) bool { return span.Type == "table_grid" }) {
		class := "paragraph"
		content, place := p.blockContent(identifier, node, &class)
		return "<div id=\"" + htmlkit.Escape(identifier) + "\" data-block=\"" + kind + "\" class=\"" + class + "\"" + place +
			p.blockFocus(identifier) + alignAttribute(node) + p.pieceAttr(identifier) + ">" + content + "</div>"
	}
	if kind == "note" {
		return p.noteNode(identifier, node)
	}
	if kind == "code" {
		return p.codeNode(identifier, node)
	}
	return p.plainNode(identifier, node, kind)
}

var blockTags = map[string]string{"heading": "h2", "paragraph": "p", "display_math": "div"}

func (p *Paper) descriptionItems(list *paperdoc.Node) string {
	var builder strings.Builder
	outerDesc, outerTerm := p.inDescriptionItem, p.term
	for _, child := range list.Children {
		item := p.node(child)
		if item.Type != "list_item" {
			p.inDescriptionItem = false
			builder.WriteString(p.renderNode(child))
			continue
		}
		p.inDescriptionItem = true
		p.term = ""
		body := p.children(item)
		builder.WriteString("<div id=\"" + htmlkit.Escape(child) + "\" data-structure=\"list_item\" class=\"list_item\"" +
			listStyle(item) + ">" + termHTML(p.term) + "<dd class=\"description-body\">" + body + "</dd></div>")
	}
	p.inDescriptionItem, p.term = outerDesc, outerTerm
	return builder.String()
}

// containerNode is a structure with a tag of its own and its children.
func (p *Paper) containerNode(identifier string, node *paperdoc.Node, kind, tag string) string {
	attributes := ""
	switch kind {
	case "section":
		attributes = p.sectionAttributes(identifier, node)
	case "theorem", "proof":
		attributes = p.groupAttributes(node, kind)
	}
	outerProof, outerQED := p.inProof, p.qedFilled
	if kind == "proof" {
		p.inProof = true
	}
	if kind == "proof" || kind == "theorem" {
		p.qedFilled = qedFilledNode(node)
	}
	content := p.children(node)
	p.inProof, p.qedFilled = outerProof, outerQED
	return "<" + tag + " id=\"" + htmlkit.Escape(identifier) + "\" data-structure=\"" + kind + "\" class=\"" + kind + "\"" + attributes + ">" +
		content + "</" + tag + ">"
}

// plainNode is HTML#render_node.
func (p *Paper) plainNode(identifier string, node *paperdoc.Node, kind string) string {
	if family := BlockFamilyNode(node); family != "" {
		return p.blockNode(identifier, node, family)
	}
	// A container the registry gives a tag (schemas/roles.json) renders generically; section, theorem and proof add
	// their attributes.
	if role, _ := roles.Lookup(kind); role.HTML != "" && role.HTML != roles.Special {
		return p.containerNode(identifier, node, kind, role.HTML)
	}
	tag, ok := blockTags[kind]
	if !ok {
		failLookup(rubyInspect(kind))
	}
	listKind, label := p.listItemKind, p.itemLabel
	p.listItemKind, p.itemLabel = "", nil
	class, name := kind, ""
	outerHeading := p.inHeading
	switch {
	case kind == "heading":
		p.inHeading = true
	case kind == "paragraph":
		p.runin, name = p.runinTitleOf(identifier, node), p.handRole(identifier)
		if identifier == p.titleBlock() && !p.titleInferred {
			p.inHeading = true
		}
		if listKind != "" && p.runin.spans == 0 && len(node.ProgramLines) == 0 && !hasTabGaps(node.Content) {
			p.pendingListKind, p.pendingLabel = listKind, label
		}
		p.dropCap = p.dropCapOf(identifier, node)
	}
	p.inDisplay = kind == "display_math"
	content, place := p.blockContent(identifier, node, &class)
	p.pendingListKind, p.pendingLabel = "", nil
	content = p.takeTerm(content, node.Align == nil && place == "")
	p.inHeading = outerHeading
	switch {
	case kind == "heading":
		content = hideHeadingRules(content)
		tag, name = p.headingTag(identifier), headingName(node, content)
		if name != ` aria-hidden="true"` && !p.separateNumberCandidate(identifier) {
			name += ` tabindex="-1"`
		}
	case kind == "paragraph" && p.handTitle(identifier):
		tag, class = p.handTitleTag(), kind+" hand-title"
	case kind == "paragraph" && identifier == p.titleBlock():
		tag, class = "h1", kind+" title"
		if slices.ContainsFunc(node.Content, func(span *paperdoc.Span) bool { return span.LineBreak }) {
			class += " title-line"
		}
	case kind == "paragraph" && slices.Contains(p.titleBlocks(), identifier):
		class += " title-line"
	}
	name += p.titleName(tag, name, content, node) + p.blockMarks(identifier, node, kind, tag) + alignAttribute(node)
	// Bibliography entries are paragraphs: only a paragraph block can receive an entry's back links.
	if kind == "paragraph" {
		content += p.citationSlot(identifier)
	}
	return "<" + tag + " id=\"" + htmlkit.Escape(identifier) + "\" data-block=\"" + kind + "\" class=\"" + class + "\"" + place + name + ">" +
		content + "</" + tag + ">"
}

// blockMarks are the attributes that say how a paragraph or a display stands: in its group or list, close to the block before it, in large
// letters, with a part at the right end of its line.
func (p *Paper) blockMarks(identifier string, node *paperdoc.Node, kind, tag string) string {
	if kind != "paragraph" && kind != "display_math" {
		return p.pieceAttr(identifier)
	}
	marks := p.blockFocus(identifier) + p.equationGroup(identifier, node) + p.alignedRowMark(identifier, node)
	if kind != "paragraph" {
		return marks + p.pieceAttr(identifier)
	}
	marks += p.contentsMark(identifier)
	if node.Close {
		marks += " data-close"
	}
	if (tag == "p" || p.handTitle(identifier)) && p.largeText(node) {
		marks += " data-large"
	}
	if !p.inHeading && len(findFlushRight(node.Content, false).gaps) > 0 {
		marks += " data-flush-right"
	}
	return marks + p.pieceAttr(identifier)
}

// blockContent is the markup of a block's content; a line of an algorithm adds its class and has the style that places it.
func (p *Paper) blockContent(identifier string, node *paperdoc.Node, class *string) (content, style string) {
	spans := p.frameRules(identifier, node.Content)
	if target := p.contentsTarget(identifier); target != "" {
		return p.contentsEntry(target, spans), ""
	}
	if len(node.ProgramLines) > 0 {
		program, style, content := p.programLines(node, spans)
		*class += program
		return content, style
	}
	if node.Type == "paragraph" && !hasTableGrid(spans) {
		if edges := p.acrossRules(spans); edges.any() {
			p.floatRuled = true
			attr, border := acrossRuleAttrs(edges)
			return p.spans(hideRules(spans, edges.hidden)), attr + ` style="` + border + `"`
		}
	}
	if node.Type == "paragraph" && !p.inFloat && node.Semantics != nil && !hasTableGrid(spans) {
		if body, attr, ok := p.pictureParagraph(node, spans); ok {
			return body, attr
		}
	}
	return p.spans(spans), ""
}

// backrefAnchor is a back link to a calling place: a doc-backlink anchor with its accessible
// name, its return arrow (and visible position for citations), and the note position attribute
// that spaces repeated returns.
func backrefAnchor(kind, href, label, position, text string) string {
	attr := ""
	if position != "" {
		attr = ` data-` + kind + `-position="` + htmlkit.Escape(position) + `"`
	}
	return `<a data-` + kind + `-backref role="doc-backlink" href="#` + htmlkit.Escape(href) +
		`" aria-label="` + htmlkit.Escape(label) + `"` + attr + `>` + htmlkit.Escape(text) + `</a>`
}

func (p *Paper) noteNode(identifier string, note *paperdoc.Node) string {
	var labels strings.Builder
	for _, label := range note.Labels {
		var content string
		if label.Style != nil {
			text := label.Text
			content = p.renderSpan(&paperdoc.Span{Type: "text", Text: &text, Style: label.Style})
		} else {
			content = htmlkit.Escape(label.Text)
		}
		// A mark set as a formula prints as its mark; the label is the anchor of the formula it owns.
		owned := ""
		if label.Math != nil {
			owned = " id=\"" + htmlkit.Escape(*label.Math) + "\""
		}
		labels.WriteString("<span data-note-label data-block-target=\"" + htmlkit.Escape(label.Block) + "\"" + owned + ">" + content + "</span>" + noteSpace)
	}
	var links strings.Builder
	for index, callsite := range note.Callsites {
		position := ""
		if len(note.Callsites) > 1 {
			position = itoa(index + 1)
		}
		links.WriteString(backrefAnchor("note", callsite.ID, noteReturnName(note, index), position, "↩"))
	}
	number := mustString(note.Number, "number")
	focus := ""
	if len(note.Callsites) > 0 {
		focus = ` tabindex="-1"`
	}
	return "<aside id=\"" + htmlkit.Escape(identifier) + "\" data-note=\"" + htmlkit.Escape(number) + "\"" + noteRoleFor(note) + focus + ">" +
		"<div data-note-labels>" + labels.String() + "</div>" + p.children(note) + "<div data-note-backlinks>" + links.String() + "</div></aside>"
}

func (p *Paper) floatNode(node *paperdoc.Node) string {
	kind := node.Type
	id := node.ID
	if kind == "float_caption" {
		outer := p.inCaption
		p.inCaption = true
		content := p.children(node)
		p.inCaption = outer
		if p.inlineCaptions[id] {
			return "<div id=\"" + htmlkit.Escape(id) + "\" data-structure=\"float_caption\" class=\"figcaption\">" + content + "</div>"
		}
		return "<figcaption id=\"" + htmlkit.Escape(id) + "\" data-structure=\"float_caption\">" + content + "</figcaption>"
	}
	for caption, tag := range htmlkit.CaptionTagsNode(node, p.doc.Nodes) {
		if tag == "div" {
			if p.inlineCaptions == nil {
				p.inlineCaptions = map[string]bool{}
			}
			p.inlineCaptions[caption] = true
		}
	}
	outerCaption := p.caption
	p.caption = nil
	outerPanels := p.panels
	p.panels = htmlkit.FloatPanels(node, p.doc.Nodes)
	captions := figures.CaptionGroups(node.Children, func(id string) bool { return p.node(id).Type == "float_caption" })
	if kind == "table_float" && captions != nil {
		p.nameTables(node)
	}
	grid := gridOf(node, p.doc.Nodes)
	outerCaptured := p.captured
	p.captured = grid.captured
	outerInFloat, outerFloatWidth, outerFloatRuled := p.inFloat, p.floatWidth, p.floatRuled
	if kind == "figure_float" {
		p.inFloat, p.floatWidth, p.floatRuled = true, 0, false
		if node.Semantics != nil && node.Semantics.WidthSP != nil {
			p.floatWidth = *node.Semantics.WidthSP
		}
	}
	content := numberDescriptions(p.captionedChildren(node, captions, grid.children))
	ruled := kind == "figure_float" && p.floatRuled
	p.inFloat, p.floatWidth, p.floatRuled = outerInFloat, outerFloatWidth, outerFloatRuled
	p.captured = outerCaptured
	p.caption = outerCaption
	p.panels = outerPanels
	label, style := "", "margin:0"
	if grid.style != "" {
		label, style = " data-pictures=\"grid\"", style+";"+grid.style
	}
	if ruled {
		label += " data-ruled"
	}
	if htmlkit.FigureGroupedNode(p.root, node, p.doc.Nodes) {
		label += " role=\"group\""
	}
	label += p.floatName(node)
	return "<figure id=\"" + htmlkit.Escape(id) + "\" data-structure=\"" + kind + "\" class=\"" + kind + "\" style=\"" + style + "\"" + label + ">" + content + "</figure>"
}
