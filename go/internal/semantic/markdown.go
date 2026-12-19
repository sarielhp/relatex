package semantic

import (
	"cmp"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/authortex"
	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/mathexport"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/roles"
)

// mathEnd marks where inline math closes; Pandoc does not close it at a `$` a digit follows
// ($\leq$500), so an empty comment goes between. Only with the author's math (decision 064).
const mathEnd = "\U0000E020"

// closeInlineMath is MarkdownExport#render's gsub(/MATH_END(?=\d)/, '<!-- -->').delete(MATH_END).
func closeInlineMath(text string) string {
	if !strings.Contains(text, mathEnd) {
		return text
	}
	var builder strings.Builder
	for {
		at := strings.Index(text, mathEnd)
		if at < 0 {
			builder.WriteString(text)
			break
		}
		builder.WriteString(text[:at])
		text = text[at+len(mathEnd):]
		if next, _ := utf8.DecodeRuneInString(text); text != "" && next >= '0' && next <= '9' {
			builder.WriteString("<!-- -->")
		}
	}
	return builder.String()
}

// markdown is MarkdownExport with MarkdownAuthorMath.
type markdown struct {
	*export
	translator *mathexport.TeX
	groupRows  map[any][]*paperdoc.Node
}

func (m *markdown) header() string {
	notice := "<!-- Math uses normalized export TeX or native MathML derived from retained presentation evidence. -->\n\n"
	if _, ok := m.doc.Extra["math_macros"]; ok {
		notice = "<!-- Math is the author's TeX where retypesetting verified it, else normalized export TeX or " +
			"native MathML derived from retained presentation evidence. -->\n\n" + m.macroBlock()
	}
	fonts := htmlkit.SourceFontsCSSOf(m.doc) + mathexport.AccentFontCSS(m.rawDoc(), m.root)
	if fonts == "" {
		return notice
	}
	return notice + "<style>" + fonts + htmlkit.LinkCSS + "</style>\n\n"
}

func (m *markdown) renderGroup(node *paperdoc.Node, children []string) string {
	body := strings.Join(children, "\n\n")
	id := node.ID
	if node.Type == "note" {
		return "<aside id=\"" + id + "\">\n\n" + body + "\n\n</aside>"
	}
	if node.Type == "list_item" && m.inDescriptionList(id) {
		return "<div id=\"" + id + "\">\n\n<dt></dt>\n\n<dd>\n\n" + body + "\n\n</dd>\n\n</div>"
	}
	role, _ := roles.Lookup(node.Type)
	tag := role.Markdown
	if tag == "" || tag == roles.Special {
		fail("Unsupported Markdown structure: %s", node.Type)
	}
	style := ""
	if tag == "ol" || tag == "ul" {
		style = ` style="list-style-type:none"`
	}
	// An item whose marker a beamer theme draws (decision 127) shows it as its list style.
	if node.Marker != nil && tag == "li" {
		style = ` style="list-style-type:` + node.Marker.Shape + `"`
	}
	return "<" + tag + " id=\"" + id + "\"" + style + ">\n\n" + body + "\n\n</" + tag + ">"
}

func (m *markdown) inDescriptionList(id string) bool {
	for _, candidate := range m.doc.Nodes {
		if candidate != nil && candidate.Type == "description_list" && slices.Contains(candidate.Children, id) {
			return true
		}
	}
	return false
}

// sectionNumber is /\A(\d+(?:\.\d+)*\.?)(?=[\p{L}<*_])/ with the lookahead consumed: Go's
// regexp picks the submatch a backtracking engine would.
var sectionNumber = regexp.MustCompile(`\A(\d+(?:\.\d+)*\.?)([\p{L}<*_])`)

// separatedNumber is the heading's text with a space after its number where the reading glued the two
// ("2.1Results"). It consumes typed HeadingParts first, falling back to PrintedNumber or the legacy
// sectionNumber pattern for older document.json files.
func separatedNumber(node *paperdoc.Node, body string) string {
	if node != nil && node.Semantics != nil && node.Semantics.HeadingParts != nil && node.Semantics.HeadingParts.Number != "" {
		if separated, handled := separateWithNumber(node.Semantics.HeadingParts.Number, body); handled {
			return separated
		}
		return body
	}
	if node == nil || node.Semantics == nil || node.Semantics.PrintedNumber == nil {
		if match := sectionNumber.FindStringSubmatchIndex(body); match != nil {
			return body[:match[3]] + " " + body[match[3]:]
		}
		return body
	}
	separated, _ := separateWithNumber(*node.Semantics.PrintedNumber, body)
	return separated
}

func separateWithNumber(printed, body string) (string, bool) {
	last, _ := utf8.DecodeLastRuneInString(printed)
	if printed == "" || unicode.IsLetter(last) {
		return body, true
	}
	for _, number := range []string{printed + ".", printed} {
		if rest, found := strings.CutPrefix(body, number); found && glued.MatchString(rest) {
			return number + " " + rest, true
		}
	}
	return body, false
}

// glued is a heading text that runs on from its number without a space.
var glued = regexp.MustCompile(`\A[\p{L}<*_]`)

func (m *markdown) block(node *paperdoc.Node, body string) string {
	anchor := "<a id=\"" + node.ID + "\"></a>\n\n"
	switch node.Type {
	case "heading":
		return anchor + "## " + separatedNumber(node, body)
	case "paragraph", "display_math":
		return anchor + body
	}
	fail("Unsupported Markdown block: %s", node.Type)
	return ""
}

var markdownSpecial = strings.NewReplacer(`\`, `\\`, "`", "\\`", "*", `\*`, "_", `\_`, "[", `\[`, "]", `\]`, "<", `\<`, ">", `\>`, "$", `\$`)

func (m *markdown) styledText(span *paperdoc.Span) string {
	value := markdownSpecial.Replace(spokenText(span))
	if strip(value) == "" {
		return value
	}
	if span.Style == nil {
		return scripted(span, underlined(span, value))
	}
	trimmed := strings.TrimLeft(value, spaceCharacters)
	before := value[:len(value)-len(trimmed)]
	after := trimmed[len(strings.TrimRight(trimmed, spaceCharacters)):]
	if strings.TrimRight(value, spaceCharacters) == "" {
		after = ""
	}
	value = strip(value)
	if strings.HasPrefix(mustString(span.Style.Series, "series"), "b") {
		value = "**" + value + "**"
	}
	shape := mustString(span.Style.Shape, "shape")
	if shape == "it" || shape == "sl" {
		value = "*" + value + "*"
	}
	if shape == "sc" {
		value = `<span style="font-variant:small-caps">` + value + "</span>"
	}
	return before + scripted(span, underlined(span, value)) + after
}

// markdownDecorations is the CSS line of each text decoration: text-mode \underline and soul's \ul
// underline, soul's \st strikes out (decision 134).
var markdownDecorations = map[string]string{"underline": "underline", "strike": "line-through"}

// scripted: text TeX set raised or lowered (script "super" or "sub"), written as HTML (Markdown has
// none of its own). Leading white space stays outside it.
func scripted(span *paperdoc.Span, value string) string {
	if span.Script == nil || (*span.Script != "super" && *span.Script != "sub") {
		return value
	}
	tag := "sup"
	if *span.Script == "sub" {
		tag = "sub"
	}
	trimmed := strings.TrimLeft(value, spaceCharacters)
	return value[:len(value)-len(trimmed)] + "<" + tag + ">" + trimmed + "</" + tag + ">"
}

// underlined: decorated text (an underline, a strike-out) is written like small caps, as the page's
// own CSS (Markdown has no underline of its own, and CommonMark no strike-out). Leading white space
// stays outside the line.
func underlined(span *paperdoc.Span, value string) string {
	if span.Decoration == nil {
		return value
	}
	line, decorated := markdownDecorations[*span.Decoration]
	if !decorated {
		return value
	}
	trimmed := strings.TrimLeft(value, spaceCharacters)
	return value[:len(value)-len(trimmed)] + `<span style="text-decoration:` + line + `">` + trimmed + "</span>"
}

func (m *markdown) reference(span *paperdoc.Span) string {
	return m.internalLink(htmlkit.Escape(mustString(span.Text, "text")), mustString(span.Target, "target"))
}

func (m *markdown) internalLink(content string, id string) string {
	return "[" + content + "](#" + id + ")"
}

func (m *markdown) externalLink(content string, href string) string {
	return "[" + content + "](" + strings.NewReplacer("(", "%28", ")", "%29").Replace(href) + ")"
}

func (m *markdown) noteReference(span *paperdoc.Span) string {
	return "<a id=\"" + mustString(span.Callsite, "callsite") + "\" href=\"#" + mustString(span.Target, "target") + "\"><sup>" +
		htmlkit.Escape(mustString(span.Text, "text")) + "</sup></a>"
}

func (m *markdown) convert(xml string) string {
	if m.translator == nil {
		m.translator = mathexport.NewTeX("pandoc")
	}
	return m.translator.Convert(xml)
}

func (m *markdown) mathFormat() string { return "tex" }

// nativeMath is MarkdownExport#native_math_projection: the formula as native MathML, or ok
// false when even that fails.
func (m *markdown) nativeMath(node *paperdoc.Node, id, failure string) (result string, ok bool) {
	defer withoutProjection(&result, &ok)
	mathml := mustString(node.MathML, "mathml")
	xml := mathexport.ParsePaper(mathml)
	xml.SetAttribute("id", id)
	for _, child := range node.Children {
		row := m.node(child)
		element := xml.Path(mustString(row.MathMLPath, "mathml_path"))
		if element == nil {
			panic(errNilElement)
		}
		element.SetAttribute("id", child)
	}
	m.representations = m.representations.Set(id, ojson.Object{{"kind", "native_mathml"}, {"format", "mathml"},
		{"source_mathml_sha256", digest(mathml)}, {"reason", failure}, {"rendering", "unverified"}})
	return mathexport.Project(xml), true
}

var errNilElement = errorString("undefined method 'add_attribute' for nil")

type errorString string

func (e errorString) Error() string { return string(e) }

func (m *markdown) math(value string, display bool, id string) string {
	anchors := m.rowAnchors(id)
	if display {
		return anchors + "\n\n$$\n" + value + "\n$$\n\n"
	}
	end := ""
	if _, ok := m.doc.Extra["math_macros"]; ok {
		end = mathEnd
	}
	return anchors + "$" + value + "$" + end
}

func (m *markdown) rowAnchors(id string) string {
	var builder strings.Builder
	for _, child := range m.node(id).Children {
		builder.WriteString(m.rowAnchor(m.node(child)))
	}
	return builder.String()
}

// image is a figure with its description from relatex/alt.toml, else "Source figure".
func (m *markdown) image(span *paperdoc.Span) string {
	alt := "Source figure"
	if span.Alt != nil && strings.TrimSpace(*span.Alt) != "" {
		alt = markdownAlt.Replace(*span.Alt)
	}
	// A decorative image (decision 096) has an empty alternative.
	if span.Decorative != nil && *span.Decorative {
		alt = ""
	}
	return "![" + alt + "](" + m.assetFile(span) + ")"
}

// longDescription is a figure's long description (decision 110): a paragraph after the figure's.
func (m *markdown) longDescription(text string) string {
	return "*Description of the figure:* " + markdownSpecial.Replace(text)
}

// markdownAlt escapes what would end or break an image's alternative text.
var markdownAlt = strings.NewReplacer(`\`, `\\`, "[", `\[`, "]", `\]`, "\n", " ")

func (m *markdown) fallbackImage(path, _ string) string {
	return "![Formula rendered from retained MathML](" + path + ")"
}

func (m *markdown) table(grid *paperdoc.Grid, span *paperdoc.Span) string {
	for _, item := range flatMathSpans(grid) {
		id := mustString(item.Node, "node")
		m.representations = m.representations.Set(id, ojson.Object{{"kind", "native_mathml"}, {"format", "mathml"},
			{"source_mathml_sha256", digest(mustString(m.node(id).MathML, "mathml"))},
			{"reason", "Native MathML in a structured HTML table cell"}, {"rendering", "unverified"}})
	}
	return "\n\n" + m.tableGridHTML(span) + "\n\n"
}

func flatMathSpans(grid *paperdoc.Grid) []*paperdoc.Span {
	if grid == nil {
		return nil
	}
	cells := slices.Clone(grid.Cells)
	slices.SortStableFunc(cells, func(a, b *paperdoc.Cell) int {
		return cmp.Or(cmp.Compare(intOr(a.Row), intOr(b.Row)), cmp.Compare(intOr(a.Column), intOr(b.Column)))
	})
	var result []*paperdoc.Span
	for _, cell := range cells {
		for _, item := range cell.Content {
			switch item.Type {
			case "math":
				result = append(result, item)
			case "table_grid":
				result = append(result, flatMathSpans(item.Grid)...)
			}
		}
	}
	return result
}

func intOr(value *int64) int64 {
	if value == nil {
		return 0
	}
	return *value
}

// symbol: the open square, or an author's QED mark as drawn (decision 176): its glyphs or its image without alt text.
func (m *markdown) symbol(span *paperdoc.Span) string {
	name := ""
	if span.Name != nil {
		name = *span.Name
	}
	switch {
	case name == "qed_open_square":
		return "□"
	case name != "qed":
		fail("Unsupported Markdown symbol")
	}
	if span.Image != nil {
		return m.image(span.Image)
	}
	if span.Text != nil {
		return markdownSpecial.Replace(*span.Text)
	}
	return "□"
}

// rule: Markdown has no rule inline; raw HTML keeps the bar at its size.
func (m *markdown) rule(span *paperdoc.Span) string {
	return "<span style=\"" + htmlkit.RuleCSSSpan(span) + "\"></span>"
}

func (m *markdown) pageTotal(node *paperdoc.Node) string {
	value := toS(mustInt(node.Count, "count"))
	if rendered, ok := renderedContent(node, m.renderSpan); ok {
		value = rendered
	}
	return "<a id=\"" + node.ID + "\"></a>Source PDF: " + value + " pages."
}

func (m *markdown) rowAnchor(node *paperdoc.Node) string {
	return "<a id=\"" + node.ID + "\"></a>"
}

// mathSpan is MarkdownAuthorMath#math_span: a verified formula as its author wrote it.
func (m *markdown) mathSpan(span *paperdoc.Span, owner *paperdoc.Node) string {
	id := mustString(span.Node, "node")
	node := m.node(id)
	mathml := mustString(node.MathML, "mathml")
	text, ok := m.authorMath(node)
	if !ok {
		if formula, proven := m.formulaMath(node); proven {
			m.representations = m.representations.Set(id, ojson.Object{{"kind", "formula_tex"}, {"format", "tex"},
				{"source_mathml_sha256", digest(mathml)}})
			return m.math(formula, owner.Type == "display_math", id)
		}
		return m.semanticMath(span, owner)
	}
	representation := ojson.Object{{"kind", "author_tex"}, {"format", "tex"}, {"source_mathml_sha256", digest(mathml)}}
	if text == "" {
		m.representations = m.representations.Set(id, append(representation, ojson.Pair{"written_in", "first_row"}))
		return m.rowAnchors(id)
	}
	m.representations = m.representations.Set(id, representation)
	return m.math(text, owner.Type == "display_math", id)
}

// formulaMath is the formula TeX written from the node's MathML (decision 141), when the round trip
// proved it and Markdown's renderers take it: an alignment as its inner environment, without row
// numbers (the row anchors serve references), and no "$" that would end Markdown's math.
func (m *markdown) formulaMath(node *paperdoc.Node) (string, bool) {
	if node == nil || node.FormulaTeX == nil {
		return "", false
	}
	text := fetchString(node.FormulaTeX, "text")
	if environment, has := node.FormulaTeX["environment"].(string); has && environment != "" {
		name, known := inner[environment]
		if !known || hasTag(text) {
			return "", false
		}
		text = "\\begin{" + name + "}\n" + text + "\n\\end{" + name + "}"
	}
	if strings.Contains(text, "$") || !m.katex(text) {
		return "", false
	}
	return text, true
}

// inner is MarkdownAuthorMath::INNER: a display environment of rows becomes the inner
// environment Markdown math takes.
var inner = map[string]string{"align": "aligned", "align*": "aligned", "flalign": "aligned", "flalign*": "aligned",
	"eqnarray": "aligned", "eqnarray*": "aligned", "gather": "gathered", "gather*": "gathered",
	"alignat": "alignedat", "alignat*": "alignedat"}

// pandocUnsupported: commands KaTeX takes but Pandoc's TeX reader rejects.
var pandocUnsupported = []string{"rm", "bf", "it", "sl", "sf", "tt", "cal", "frak", "Bbb", "em", "sc", "textup", "textnormal", "smash",
	"hspace", "over", "atop", "copyright", "varprojlim", "varliminf", "thicksim", "bigm", "tiny", "hbox", "hskip"}

// pandocUnparsed: constructs Pandoc's TeX reader cannot parse.
var pandocUnparsed = regexp.MustCompile(`\\begin[ \t\n\v\f\r]*\{array\}[ \t\n\v\f\r]*\[|\\(?:tilde|bar|hat|check|vec|dot|ddot|breve|acute|grave|` +
	`widetilde|widehat|overline)[ \t\n\v\f\r]*\\[A-Za-z]+[ \t\n\v\f\r]*\{|\\~`)

var (
	singleEnvironments = []string{"equation", "equation*", "displaymath", "math"}
	commandName        = regexp.MustCompile(`\\([A-Za-z]+)`)
	beginEnvironment   = regexp.MustCompile(`\\begin[ \t\n\v\f\r]*\{([^{}]+)\}`)
	numbering          = regexp.MustCompile(`\\(?:nonumber|notag)`)
	inlineBreak        = regexp.MustCompile(`[ \t\n\v\f\r]*\n[ \t\n\v\f\r]*`)
)

// authorMath is the author's TeX for a math node: "" for a row another row already wrote;
// ok false to fall back.
func (m *markdown) authorMath(node *paperdoc.Node) (string, bool) {
	if node == nil || node.Tex == nil || node.Tex["status"] != "verified" {
		return "", false
	}
	if truthy(node.Tex["group"]) {
		return m.groupMath(node)
	}
	macros, _ := m.doc.Extra["math_macros"].(map[string]any)
	text := authortex.Shipped(fetchString(node.Tex, "text"))
	usable := true
	if node.Tex["form"] == "environment" {
		text, usable = singleEnvironment(node.Tex, text)
	}
	if usable {
		text, usable = authortex.ExpandPairedVariants(text, macros)
	}
	if !usable || !m.katex(text) {
		return "", false
	}
	if node.Tex["form"] == "inline" {
		text = inlineBreak.ReplaceAllString(text, " ")
	}
	return text, true
}

func singleEnvironment(tex map[string]any, text string) (string, bool) {
	environment := fetchString(tex, "environment")
	if contains(singleEnvironments, environment) {
		return text, true
	}
	name, ok := inner[environment]
	if !ok || hasTag(text) {
		return "", false
	}
	return "\\begin{" + name + "}\n" + unnumbered(text) + "\n\\end{" + name + "}", true
}

// hasTag is /\\tag\b/: "\tag" not followed by a word character (Onigmo's boundary is
// Unicode-aware).
func hasTag(text string) bool {
	for offset := 0; ; {
		at := strings.Index(text[offset:], `\tag`)
		if at < 0 {
			return false
		}
		end := offset + at + len(`\tag`)
		next, _ := utf8.DecodeRuneInString(text[end:])
		if end >= len(text) || !isWord(next) {
			return true
		}
		offset = end
	}
}

func isWord(character rune) bool {
	return unicode.IsLetter(character) || unicode.IsDigit(character) || character == '_' || unicode.Is(unicode.Mn, character)
}

// unnumbered: without numbering commands, and without the blank lines they leave (a blank
// line ends Markdown math).
func unnumbered(text string) string {
	return strip(withoutBlankLines(removeWordMatches(text, numbering)))
}

// removeWordMatches is gsub(/\\(?:nonumber|notag)\b/, ”): a match counts only at a word
// boundary.
func removeWordMatches(text string, pattern *regexp.Regexp) string {
	var builder strings.Builder
	cursor := 0
	for _, match := range pattern.FindAllStringIndex(text, -1) {
		next, _ := utf8.DecodeRuneInString(text[match[1]:])
		if match[1] < len(text) && isWord(next) {
			continue
		}
		builder.WriteString(text[cursor:match[0]])
		cursor = match[1]
	}
	return builder.String() + text[cursor:]
}

func (m *markdown) groupMath(node *paperdoc.Node) (string, bool) {
	tex := node.Tex
	rows := m.rowsOf(fetch(tex, "group"))
	name, known := inner[fetchString(tex, "environment")]
	macros, _ := m.doc.Extra["math_macros"].(map[string]any)
	texts := []string{}
	usable := known && equalValues(int64(len(rows)), fetch(tex, "rows"))
	for _, row := range rows {
		rowText := unnumbered(authortex.Shipped(fetchString(row.Tex, "text")))
		expanded, ok := authortex.ExpandPairedVariants(rowText, macros)
		if !ok {
			usable = false
		}
		texts = append(texts, expanded)
	}
	for index, row := range rows {
		usable = usable && row.Tex["status"] == "verified" && !hasTag(texts[index]) && m.katex(texts[index])
	}
	if !usable {
		return "", false
	}
	if !equalValues(fetch(tex, "row"), int64(1)) {
		return "", true
	}
	return "\\begin{" + name + "}\n" + strings.Join(texts, "\\\\\n") + "\n\\end{" + name + "}", true
}

func (m *markdown) rowsOf(group any) []*paperdoc.Node {
	if m.groupRows == nil {
		m.groupRows = map[any][]*paperdoc.Node{}
		for _, id := range sortedNodeIDs(m.doc.Nodes) {
			node := m.doc.Nodes[id]
			if node != nil && node.Type == "math" && node.Tex != nil && truthy(node.Tex["group"]) {
				m.groupRows[node.Tex["group"]] = append(m.groupRows[node.Tex["group"]], node)
			}
		}
		for key, rows := range m.groupRows {
			sort.SliceStable(rows, func(a, b int) bool {
				return fetchInt(rows[a].Tex, "row") < fetchInt(rows[b].Tex, "row")
			})
			m.groupRows[key] = rows
		}
	}
	rows, ok := m.groupRows[group]
	if !ok {
		failLookup(toS(group))
	}
	return rows
}

func sortedNodeIDs(nodes map[string]*paperdoc.Node) []string {
	ids := make([]string, 0, len(nodes))
	for id := range nodes {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// katexSupport is the command and environment names one root's KaTeX profile knows.
type katexSupport struct {
	commands map[string]bool
	envs     map[string]bool
}

var (
	katexMu     sync.Mutex
	katexByRoot = map[string]*katexSupport{}
)

func loadKaTeX(root string) *katexSupport {
	katexMu.Lock()
	defer katexMu.Unlock()
	if support, ok := katexByRoot[root]; ok {
		return support
	}
	file, err := os.Open(filepath.Join(root, "profiles", "katex-support.json"))
	if err != nil {
		fail("%v", err)
	}
	defer func() { _ = file.Close() }()
	value, err := canonjson.Decode(file)
	if err != nil {
		fail("%v", err)
	}
	profile, ok := value.(map[string]any)
	if !ok {
		fail("expected an object, got %T", value)
	}
	support := &katexSupport{commands: map[string]bool{}, envs: map[string]bool{}}
	for _, name := range fetchList(profile, "commands") {
		support.commands[asString(name)] = true
	}
	for _, name := range fetchList(profile, "environments") {
		support.envs[asString(name)] = true
	}
	katexByRoot[root] = support
	return support
}

// used is MathMacros.used: the control-sequence names a TeX text uses.
func used(text string) []string {
	result := []string{}
	for _, match := range commandName.FindAllStringSubmatch(text, -1) {
		if !contains(result, match[1]) {
			result = append(result, match[1])
		}
	}
	return result
}

// usedBy is MathMacros.used_by: the kept macros a set of texts uses, closed under use.
func usedBy(kept map[string]any, texts []string) map[string]any {
	wanted := []string{}
	for _, text := range texts {
		for _, name := range used(text) {
			if _, ok := kept[name]; ok && !contains(wanted, name) {
				wanted = append(wanted, name)
			}
		}
	}
	for {
		more := []string{}
		for _, name := range wanted {
			for _, inner := range used(fetchString(fetchMap(kept, name), "body")) {
				if _, ok := kept[inner]; ok && !contains(wanted, inner) && !contains(more, inner) {
					more = append(more, inner)
				}
			}
		}
		if len(more) == 0 {
			break
		}
		wanted = append(wanted, more...)
	}
	result := map[string]any{}
	for _, name := range wanted {
		result[name] = kept[name]
	}
	return result
}

// katex: KaTeX knows every command and environment the formula uses, and those of its
// macros, and Pandoc's TeX reader does too.
func (m *markdown) katex(text string) bool {
	support := loadKaTeX(m.root)
	macros, _ := m.doc.Extra["math_macros"].(map[string]any)
	texts := []string{text}
	for _, name := range sortedKeys(usedBy(macros, []string{text})) {
		texts = append(texts, fetchString(fetchMap(macros, name), "body"))
	}
	for _, part := range texts {
		if authortex.PairedVariant(part, macros) {
			return false
		}
		for _, name := range used(part) {
			if _, macro := macros[name]; macro {
				continue
			}
			if !support.commands[name] || contains(pandocUnsupported, name) {
				return false
			}
		}
		for _, match := range beginEnvironment.FindAllStringSubmatch(part, -1) {
			if !support.envs[match[1]] {
				return false
			}
		}
		if pandocUnparsed.MatchString(part) {
			return false
		}
	}
	return true
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// macroBlock: the kept macros the written formulas use, as definitions Pandoc, MathJax and
// KaTeX read.
func (m *markdown) macroBlock() string {
	texts := []string{}
	for _, id := range sortedNodeIDs(m.doc.Nodes) {
		node := m.doc.Nodes[id]
		if node != nil && node.Type == "math" && node.Tex != nil && node.Tex["status"] == "verified" {
			if text, ok := node.Tex["text"].(string); ok {
				texts = append(texts, text)
			}
		}
	}
	macros, _ := m.doc.Extra["math_macros"].(map[string]any)
	kept := usedBy(macros, texts)
	if len(kept) == 0 {
		return ""
	}
	return authortex.Block(kept) + "\n\n"
}
