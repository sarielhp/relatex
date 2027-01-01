package bibliography

import (
	_ "embed"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/bibclean"
	"github.com/sarielhp/relatex/internal/bibstyle"
	"github.com/sarielhp/relatex/internal/fold"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
	"github.com/sarielhp/relatex/internal/typstvendor"
)

// The styled bibliography (decision 172; plans/archive/typst-bibliography.md phase 3). A document whose
// bibliography BibTeX or biber made from .bib files gets references.bib (relatex bibclean, the entries
// the paper printed), the style found along BSTINPUTS (bibstyle.typ), the vendored Pergamon (support/vendor/)
// and bibliography.typ, which prints the entries where the paper printed them. It ships only when every
// entry Pergamon prints equals the model's (bibcheck.go); otherwise the export keeps literal entries and
// its report says why (a warning when a style was found).

//go:embed bibliography.typ
var bibliographyTemplate string

// Files of a styled bibliography: references.bib beside main.typ, the others in support/.
const (
	ReferencesFile   = "references.bib"
	StyleFile        = "bibstyle.typ"
	BibliographyFile = "bibliography.typ"
	checkFile        = "bibcheck.typ"
)

// Statuses of an export's bibliography.
const (
	StatusStyled  = "styled"
	StatusLiteral = "literal"
)

// maxReported bounds the differing entries a report lists.
const maxReported = 20

// BibReport records whether the export shipped a styled bibliography or kept literal entries.
type BibReport struct {
	Status    string
	Processor string
	Names     []string
	Path      string
	Style     *BibStyleRecord
	Databases []BibDatabaseRecord
	Entries   int64
	Differing []BibDiff
	Reason    string
}

// BibStyleRecord describes the Typst bibliography style selected for the export.
type BibStyleRecord struct {
	Name, Path, SHA256, Origin string
}

// BibDatabaseRecord describes one .bib database file used for the export.
type BibDatabaseRecord struct {
	Path   string
	SHA256 *string
}

// Bibliography is what a styled bibliography is made from; nil (a bundle export) writes literal
// entries and records nothing.
type Bibliography struct {
	// Processor is biber or bibtex; "" when the build ran neither (a hand-written thebibliography).
	Processor string
	// Names are the style names the build loaded, most specific first.
	Names []string
	// Style is the style file found; nil when none was.
	Style *bibstyle.Style
	// Path is the BSTINPUTS path searched.
	Path string
	// Databases are the .bib files, resolved; Missing are the names not found.
	Databases []string
	Missing   []string
	// Typst is the typst executable; "" when there is none.
	Typst string
	// Root is the resource root (the vendored packages).
	Root string
	// Sources is the sources' root: a file inside it is recorded by its path there, not where the run put it.
	Sources string
	// Document holds text macros defined by local TeX files in the build recorder.
	Document bibclean.DocumentMacros
}

// styledBibliography is a bibliography written by Pergamon: the block that prints it, every entry
// block, and each model key's .bib key.
type styledBibliography struct {
	first    string
	blocks   map[string]bool
	keys     map[string]string
	numbered bool
	// elements are the keys whose figure prints the model's number; the others are link targets.
	elements map[string]bool
}

// bibEntry is one entry the paper printed.
type bibEntry struct {
	key      string
	bibKey   string
	block    string
	node     *paperdoc.Node
	cited    bool
	numbered bool
	element  bool
}

// StyleBibliography decides between a styled and a literal bibliography and records why.
// It installs the styled bibliography as ctx.Bibliography and returns the report (nil without inputs).
func StyleBibliography(ctx *core.Ctx, b *Bibliography) *BibReport {
	if b == nil {
		return nil
	}
	report := &BibReport{
		Status:    StatusLiteral,
		Processor: b.Processor,
		Names:     slices.Clone(b.Names),
		Path:      b.Path,
		Style:     b.styleRecord(),
		Databases: b.databaseRecords(),
	}
	entries, reason := bibliographyEntries(ctx)
	if reason == "" {
		reason = b.unusable()
	}
	if reason == "" {
		var differing []BibDiff
		reason, differing = attemptStyled(ctx, b, entries)
		if len(differing) > 0 {
			report.Differing = differing
		}
	}
	report.Entries = int64(len(ctx.Citations.Entries()))
	if reason != "" {
		report.Reason = reason
		removeStyledFiles(ctx.Doc.Directory)
		return report
	}
	report.Status = StatusStyled
	ctx.Bibliography = newStyled(entries)
	return report
}

// Styled reports whether Pergamon prints the bibliography (a nil state: it does not).
func (s *styledBibliography) Styled() bool { return s != nil }

// StyledBlock reports whether the block is one of the styled bibliography's entries.
func (s *styledBibliography) StyledBlock(id string) bool { return s != nil && s.blocks[id] }

// styledState is the bibliography construct's own state, nil while the bibliography is literal.
func styledState(ctx *core.Ctx) *styledBibliography {
	state, _ := ctx.Bibliography.(*styledBibliography)
	return state
}

// unusable says why the inputs cannot make a styled bibliography, "" when they can.
func (b *Bibliography) unusable() string {
	switch {
	case b.Processor == "":
		return "the bibliography is not made from .bib files (no BibTeX or biber run)"
	case b.Style == nil:
		return fmt.Sprintf("no Typst style %s along BSTINPUTS (%s) or in relatex's library", typNames(b.Names), b.Path)
	case len(b.Missing) > 0:
		return "bibliography databases not found: " + strings.Join(b.Missing, ", ")
	case len(b.Databases) == 0:
		return "the build named no bibliography database"
	case b.Typst == "":
		return "typst is not available to check the styled bibliography"
	}
	return ""
}

func typNames(names []string) string {
	if len(names) == 0 {
		return "(the build named no style)"
	}
	files := make([]string, len(names))
	for index, name := range names {
		files[index] = name + ".typ"
	}
	return strings.Join(files, ", ")
}

func newStyled(entries []bibEntry) *styledBibliography {
	styled := &styledBibliography{first: entries[0].block, blocks: map[string]bool{}, keys: map[string]string{},
		numbered: entries[0].numbered, elements: map[string]bool{}}
	for _, entry := range entries {
		styled.blocks[entry.block] = true
		styled.elements[entry.key] = entry.element
		styled.keys[entry.key] = entry.bibKey
	}
	return styled
}

// bibliographyEntries are the entries the paper printed, in order, when they can be one styled
// bibliography: one key per item, unique keys, the items one run of siblings, all with a printed label
// or none.
func bibliographyEntries(ctx *core.Ctx) ([]bibEntry, string) {
	entries := []bibEntry{}
	seen := map[string]bool{}
	for _, entry := range ctx.Citations.Entries() {
		if entry.FirstBlock == "" {
			continue
		}
		block := entry.FirstBlock
		key := entry.Key
		if len(ctx.Citations.InBlock(block)) != 1 || seen[strings.ToLower(key)] || key == "" {
			return nil, "an item holds several keys, or a key names several items"
		}
		seen[strings.ToLower(key)] = true
		node := ctx.Node(block)
		entries = append(entries, bibEntry{key: key, block: block, node: node, cited: ctx.Citations.Cited(entry),
			numbered: bracketLabel.MatchString(markup.Marked(node)), element: printedLabel(node, entry.Number) >= 0})
	}
	if len(entries) == 0 {
		return nil, "the paper printed no bibliography entry"
	}
	if !oneRun(ctx, entries) {
		return nil, "the entries are not one run of paragraphs (several bibliographies or sections)"
	}
	for _, entry := range entries {
		if entry.numbered != entries[0].numbered {
			return nil, "some entries print a label and some do not"
		}
	}
	return entries, ""
}

// oneRun: the entries' blocks are consecutive children of one parent, in order.
func oneRun(ctx *core.Ctx, entries []bibEntry) bool {
	parent, ok := ctx.Parents.ID(entries[0].block)
	if !ok {
		return false
	}
	siblings := ctx.Node(parent).Children
	start := slices.Index(siblings, entries[0].block)
	if start < 0 || start+len(entries) > len(siblings) {
		return false
	}
	for index, entry := range entries {
		if siblings[start+index] != entry.block {
			return false
		}
	}
	return true
}

// bracketLabel is a printed label at the start of an entry ([ADM25]).
var bracketLabel = regexp.MustCompile(`\A[ \t\n\v\f\r]*\[[^\]]+\]`)

// printedLabel is where the item's text starts after its printed label ([12] or 12), -1 without one.
func printedLabel(node *paperdoc.Node, printed string) int {
	if printed == "" {
		return -1 // an item that prints no label (author-year)
	}
	pattern := regexp.MustCompile(`\A[ \t\n\v\f\r]*\[?` + regexp.QuoteMeta(printed) + `\]?[ \t\n\v\f\r]*`)
	text := markup.Marked(node)
	location := pattern.FindStringIndex(text)
	if location == nil {
		return -1
	}
	return strtext.RuneOffset(text, location[1])
}

// attemptStyled writes the styled files and checks them; the reason it failed ("" when it did not)
// and the entries that differ.
func attemptStyled(ctx *core.Ctx, b *Bibliography, entries []bibEntry) (string, []BibDiff) {
	keys := make([]string, len(entries))
	for index, entry := range entries {
		keys[index] = entry.key
	}
	placeholders := func(_ string, index int, _ string) (string, bool) { return placeholder(index), true }
	cleaned, report, err := bibclean.CleanFiles(b.Databases, bibclean.Options{Keys: keys, Math: placeholders, Document: b.Document})
	if err != nil {
		return "bibclean: " + err.Error(), nil
	}
	if reason := cleanerReason(report); reason != "" {
		return reason, nil
	}
	bibKeys(entries, report)
	if reason := writeStyledFiles(ctx, b, entries, cleaned); reason != "" {
		return reason, nil
	}
	printed, reason := runCheck(b.Typst, ctx.Doc.Directory)
	if reason != "" {
		return reason, nil
	}
	if hasPlaceholders(printed) {
		if printed, reason = substituteMath(ctx, b, entries, keys, printed); reason != "" {
			return reason, nil
		}
	}
	return compareEntries(modelTexts(ctx, entries), printed)
}

// substituteMath gives each formula of the .bib the model's formula printed in its place (decision A):
// the placeholders' printed order is the model's order of formulas in the entry.
func substituteMath(ctx *core.Ctx, b *Bibliography, entries []bibEntry, keys []string, printed []printedEntry) ([]printedEntry, string) {
	formulas, reason := mapFormulas(ctx, entries, printed)
	if reason != "" {
		return nil, reason
	}
	route := func(key string, index int, _ string) (string, bool) {
		return formulas[strings.ToLower(key)][index], true
	}
	cleaned, report, err := bibclean.CleanFiles(b.Databases, bibclean.Options{Keys: keys, Math: route, Document: b.Document})
	if err != nil {
		return nil, "bibclean: " + err.Error()
	}
	if reason := cleanerReason(report); reason != "" {
		return nil, reason
	}
	markup.WriteFile(filepath.Join(ctx.Doc.Directory, ReferencesFile), cleaned)
	return runCheck(b.Typst, ctx.Doc.Directory)
}

// mapFormulas: for each entry (by lower-case .bib key), the Typst math for each formula index of the
// .bib, "" for one the entry does not print.
func mapFormulas(ctx *core.Ctx, entries []bibEntry, printed []printedEntry) (map[string]map[int]string, string) {
	byKey := map[string]printedEntry{}
	for _, entry := range printed {
		byKey[strings.ToLower(entry.Key)] = entry
	}
	formulas := map[string]map[int]string{}
	for _, entry := range entries {
		indexes := byKey[strings.ToLower(entry.bibKey)].placeholders()
		model := EntryFormulas(ctx, entry.node)
		if len(indexes) != len(model) {
			return nil, fmt.Sprintf("the formulas of %s do not match the model's (%d printed, %d in the model)",
				entry.key, len(indexes), len(model))
		}
		mapped := map[int]string{}
		for position, index := range indexes {
			if _, repeated := mapped[index]; repeated {
				return nil, fmt.Sprintf("a formula of %s prints twice", entry.key)
			}
			typst, ok := bibMath(ctx, model[position])
			if !ok {
				return nil, fmt.Sprintf("a formula of %s has no Typst math", entry.key)
			}
			mapped[index] = "$" + strings.ReplaceAll(typst, `\`, `\\`) + "$"
		}
		formulas[strings.ToLower(entry.bibKey)] = mapped
	}
	return formulas, ""
}

// EntryFormulas are the math nodes of an entry, in order; a URL url.sty set in math mode is text.
func EntryFormulas(ctx *core.Ctx, node *paperdoc.Node) []*paperdoc.Node {
	formulas := []*paperdoc.Node{}
	for _, span := range node.Content {
		if _, isURL := urlFormula(ctx, span); span.Type == "math" && !isURL {
			formulas = append(formulas, ctx.Node(markup.ReqStr(span.Node, "node")))
		}
	}
	return formulas
}

// minURLText is the shortest link text read as an address: a title's one-letter formula inside the DOI
// link of its title is never one.
const minURLText = 4

// urlFormula: a math span that is an address url.sty typeset in math mode (biblatex's url and eprint
// fields, \url, \nolinkurl), with the characters it shows. Its text is an address (scheme://...), or the
// end of the target of the link it is in (an eprint's 2001.00001 in https://arxiv.org/abs/2001.00001).
// The .bib field holds no formula there, and Pergamon prints the characters as text (decision 173).
func urlFormula(ctx *core.Ctx, span *paperdoc.Span) (string, bool) {
	if span.Type != "math" {
		return "", false
	}
	shown := fold.Minus(strings.ReplaceAll(ctx.MathText(span), " ", ""))
	if markup.URLText.MatchString(shown) {
		return shown, true
	}
	if len(shown) < minURLText || span.ExternalLink == nil {
		return "", false
	}
	if href := ctx.ExternalHref(*span.ExternalLink); href == "" || !strings.HasSuffix(href, shown) {
		return "", false
	}
	return shown, true
}

// bibMath is a formula as Typst math, false when the writer cannot express it.
func bibMath(ctx *core.Ctx, node *paperdoc.Node) (typst string, ok bool) {
	defer func() {
		if recovered := recover(); recovered != nil {
			if _, isLoss := markup.RecoverLoss(recovered); !isLoss {
				panic(recovered)
			}
			typst, ok = "", false
		}
	}()
	return ctx.Math.Convert(markup.ReqStr(node.MathML, "mathml")), true
}

// ModelText is one entry's normalized model text as plain characters.
func ModelText(ctx *core.Ctx, key string, node *paperdoc.Node) string {
	return plainText(modelTexts(ctx, []bibEntry{{key: key, node: node}})[0].text)
}

// placeholder is a formula's stand-in in the first check: one private-use character per index, which no
// style changes.
func placeholder(index int) string { return string(rune(placeholderBase + index)) }

const placeholderBase = 0xF0000

// cleanerReason: every entry and parent must convert.
func cleanerReason(report bibclean.Report) string {
	if len(report.MissingKeys) > 0 {
		return "entries missing from the .bib files: " + strings.Join(report.MissingKeys, ", ")
	}
	if len(report.MissingParents) > 0 {
		return "crossref parents missing from the .bib files: " + strings.Join(report.MissingParents, ", ")
	}
	failed := []string{}
	for _, entry := range report.Entries {
		if entry.Status == bibclean.StatusUnconverted {
			failed = append(failed, entry.Key+" ("+entry.Reasons[0].Kind+")")
		}
	}
	if len(failed) > 0 {
		return "bibclean left entries unconverted: " + strings.Join(failed[:min(len(failed), maxReported)], ", ")
	}
	return ""
}

// bibKeys: each entry's key as the .bib spells it (BibTeX matches keys without case).
func bibKeys(entries []bibEntry, report bibclean.Report) {
	spelled := map[string]string{}
	for _, entry := range report.Entries {
		spelled[strings.ToLower(entry.Key)] = entry.Key
	}
	for index := range entries {
		entries[index].bibKey = spelled[strings.ToLower(entries[index].key)]
	}
}

// writeStyledFiles writes the vendored packages, the style, references.bib and bibliography.typ.
func writeStyledFiles(ctx *core.Ctx, b *Bibliography, entries []bibEntry, cleaned string) string {
	if _, err := typstvendor.Write(b.Root, ctx.Doc.Directory); err != nil {
		return err.Error()
	}
	pin, err := typstvendor.LoadPin(b.Root)
	if err != nil {
		return err.Error()
	}
	style, err := os.ReadFile(b.Style.Path)
	if err != nil {
		return err.Error()
	}
	if style, err = typstvendor.RewriteBeside(style, StyleFile, pin.Packages); err != nil {
		return "the style " + b.Style.Name + ".typ: " + err.Error()
	}
	markup.WriteFile(filepath.Join(ctx.Doc.Directory, markup.SupportDirectory, StyleFile), string(style))
	markup.WriteFile(filepath.Join(ctx.Doc.Directory, ReferencesFile), cleaned)
	markup.WriteFile(filepath.Join(ctx.Doc.Directory, markup.SupportDirectory, BibliographyFile), bibliographySource(ctx, entries))
	return ""
}

// bibliographySource is bibliography.typ with this paper's keys and labels.
func bibliographySource(ctx *core.Ctx, entries []bibEntry) string {
	pairs := make([]string, len(entries))
	for index, entry := range entries {
		label := "none"
		if entry.cited {
			label = strtext.TypstString(ctx.Labels.Typst(core.CitationLabel(entry.key)))
		}
		pairs[index] = strtext.TypstString(entry.bibKey) + ": " + label
	}
	numbered := "false"
	if entries[0].numbered {
		numbered = "true"
	}
	source := strings.Replace(bibliographyTemplate, "/*LABELS*/", strings.Join(pairs, ", ")+trailingColon(len(pairs)), 1)
	return strings.Replace(source, "/*NUMBERED*/", numbered, 1)
}

// trailingColon: a Typst dictionary literal needs a key; an empty one is (:).
func trailingColon(count int) string {
	if count == 0 {
		return ":"
	}
	return ""
}

// removeStyledFiles leaves a literal export without the styled bibliography's files, and without support/
// (which only they use).
func removeStyledFiles(directory string) {
	for _, name := range []string{ReferencesFile, path.Join(markup.SupportDirectory, StyleFile), path.Join(markup.SupportDirectory, BibliographyFile),
		path.Join(markup.SupportDirectory, checkFile), typstvendor.ExportDirectory} {
		if err := os.RemoveAll(filepath.Join(directory, name)); err != nil {
			stagefail.Fail("%v", err)
		}
	}
	support := filepath.Join(directory, markup.SupportDirectory)
	if left, err := os.ReadDir(support); err == nil && len(left) == 0 {
		if err := os.Remove(support); err != nil {
			stagefail.Fail("%v", err)
		}
	}
}

// ---- rendering ----

// Setup is main.typ's opening for a styled bibliography: Pergamon, the resource and the
// refsection around the paper.
func Setup(ctx *core.Ctx) string {
	if !ctx.Bibliography.Styled() {
		return ""
	}
	return "#import \"" + markup.SupportDirectory + "/" + BibliographyFile + "\": pergamon, ltd-bib-style, ltd-bibliography\n" +
		"#pergamon.add-bib-resource(read(\"" + ReferencesFile + "\"))\n" +
		"#show: pergamon.refsection.with(style: ltd-bib-style)"
}

// StyledItem prints the whole bibliography in the first entry's block; the others print nothing. Each
// cited entry's label is placed there (bibliography.typ labels its figure).
func StyledItem(ctx *core.Ctx, id string) string {
	styled := styledState(ctx)
	if id != styled.first {
		return ""
	}
	for key := range styled.keys {
		if _, ok := ctx.Labels.Lookup(core.CitationLabel(key)); ok {
			placement := markup.Anchor
			if styled.numbered && styled.elements[key] {
				placement = markup.Element
			}
			ctx.Labels.Place(core.CitationLabel(key), placement)
		}
	}
	return "#ltd-bibliography()"
}

// StyledCitation is a citation of a styled entry: Pergamon prints its label.
func StyledCitation(ctx *core.Ctx, key string) (string, bool) {
	styled := styledState(ctx)
	if styled == nil {
		return "", false
	}
	bibKey, ok := styled.keys[key]
	if !ok {
		return "", false
	}
	return "#pergamon.citen(" + strtext.TypstString(bibKey) + ");", true
}

// ---- records ----

func (b *Bibliography) styleRecord() *BibStyleRecord {
	style := b.Style
	if style == nil {
		return nil
	}
	recordedPath := b.recorded(style.Path)
	if style.Origin == bibstyle.OriginLibrary {
		// The library is a resource: its path names the resource, not where this binary unpacked it.
		recordedPath = bibstyle.Library + "/" + style.Name + ".typ"
	}
	return &BibStyleRecord{Name: style.Name, Path: recordedPath, SHA256: style.SHA256, Origin: style.Origin}
}

func (b *Bibliography) databaseRecords() []BibDatabaseRecord {
	records := make([]BibDatabaseRecord, len(b.Databases))
	for index, file := range b.Databases {
		records[index] = BibDatabaseRecord{Path: b.recorded(file), SHA256: fileSHA256(file)}
	}
	return records
}

// recorded is how the report names a file: by its path in the sources when it is one of them, else
// with the home directory as "~".
func (b *Bibliography) recorded(file string) string {
	if b.Sources != "" {
		if relative, err := filepath.Rel(b.Sources, file); err == nil && filepath.IsLocal(relative) {
			return filepath.ToSlash(relative)
		}
	}
	return homeRelative(file)
}

// homeRelative writes the home directory "~", as the run's configuration does.
func homeRelative(file string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return file
	}
	if rest, ok := strings.CutPrefix(file, home+string(filepath.Separator)); ok {
		return "~/" + filepath.ToSlash(rest)
	}
	return file
}
