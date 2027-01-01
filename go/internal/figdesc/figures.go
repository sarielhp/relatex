package figdesc

import (
	"maps"
	"math"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/figures"
	"github.com/sarielhp/relatex/internal/fold"
	"github.com/sarielhp/relatex/internal/geometry"
)

// windowLimit bounds one citation window: the text around one reference to the figure.
const windowLimit = 1200

// citationHalf is the text taken on each side of a reference before cutting at sentence ends.
const citationHalf = 400

// citingLimit is how many windows a figure keeps: one per citing block, in reading order.
const citingLimit = 3

// contextLimit bounds the joined windows handed to a drafting command (RELATEX_CONTEXT).
const contextLimit = citingLimit * windowLimit

var beforePunctuation = regexp.MustCompile(` ([.,;:!?)])`)

// PlacementMeta holds the typed placement geometry read from an image span.
type PlacementMeta struct {
	Page        int
	PageBox     string
	ViewportBP  []float64
	SourceBoxBP []float64
	Rotations   [][2]float64 // (cos, sin) pairs for rotate operations
	Stretch     int          // how far it is printed in other proportions than its file's (stretchSteps)
	BadRotate   bool
}

// ImageSpanMeta holds the typed metadata read from an image span.
type ImageSpanMeta struct {
	ID              string
	Asset           string
	HasSource       bool
	Source          string
	HasSourceFile   bool
	SourceFile      string
	SourceLine      int64
	ExternalLink    bool
	Alt             string
	AltProvenance   string
	LongDescription string
	Details         string
	Decorative      bool
	Placement       *PlacementMeta
}

// DocSpan is the minimal typed span representation used for figure context extraction.
type DocSpan struct {
	Type     string
	Text     string
	Target   string
	MathNode string
	Image    *ImageSpanMeta
}

// DocNode is the minimal typed document node used for figure context extraction.
type DocNode struct {
	Type      string
	Children  []string
	Content   []DocSpan
	TexText   string
	TexStatus string
}

// Figure is one figure file of the export and what describes it.
type Figure struct {
	Key           string // the sidecar's name for it: its file in figs/ without the extension
	File          string // the displayed file, relative to the export: figs/disk.svg
	DisplaySHA256 string // the rendered file, which can differ from the included original
	// SHA256 is the bytes the author included (the original), a drawn picture's cut of the page as printed, else the
	// displayed file's.
	SHA256 string
	Page   int // the page of that file the figure shows, 1-based; 1 when the placement names none
	// Box is the part of the page the figure shows: left, top, right, bottom in bp from its
	// top-left corner; nil when it is the page's own box.
	Box     []float64
	PageBox string // the page box Box is measured in: "mediabox", "cropbox", ...
	// Turns are the quarter turns, counterclockwise, the paper prints the figure turned by.
	Turns     int
	IDs       []string // the image spans that show it
	Floats    []string // the figure floats (node ids) holding a place of it, innermost first for each place
	Caption   string   // the caption of its figure, when it has one
	Context   string   // the windows around the references that cite it, else the paragraph before it
	Citations []string
	Places    []Place
	Panel     Panel
	Uses      []*Figure // individual placements for a repeated file, in reading order

	block      string    // the block node that shows it
	group      []*Figure // the pictures of its figure float, itself among them
	labels     string    // what the figure float prints beside its pictures, without the caption
	whole      bool      // stands for all of its group (whole.go)
	hasSpan    bool
	meta       ImageSpanMeta
	rawSpan    map[string]any
	rawDoc     map[string]any
	complexity *Complexity
}

// Stretched tells whether the picture is printed in clearly other proportions than its file's.
func (f *Figure) Stretched() bool { return f.meta.Placement != nil && f.meta.Placement.Stretch != 0 }

// Identity keeps drafts and saved decisions on the page, crop, orientation
// and proportions the reader sees. Keep unrotated sidecar keys unchanged. A figure described as a whole has the identity of all its pictures.
func (f *Figure) Identity() string {
	if f.whole {
		return f.wholeIdentity()
	}
	return f.pictureIdentity()
}

func (f *Figure) pictureIdentity() string {
	identity := f.pageIdentity()
	if f.Turns != 0 {
		identity += "#turn" + strconv.Itoa(f.Turns)
	}
	if f.Stretched() {
		identity += "#stretch" + strconv.Itoa(f.meta.Placement.Stretch)
	}
	return identity
}

func (f *Figure) pageIdentity() string {
	pageBox := f.PageBox
	if pageBox == "" {
		pageBox = "cropbox"
	}
	if f.Page <= 1 && len(f.Box) != 4 && pageBox == "cropbox" {
		return f.SHA256
	}
	identity := f.SHA256 + "#p" + strconv.Itoa(max(f.Page, 1))
	if len(f.Box) == 4 {
		identity += "#sp1:" + pageBox
		var identitySb114 strings.Builder
		for _, edge := range f.Box {
			identitySb114.WriteString(":" + strconv.FormatInt(geometry.BPToSP(edge), 10))
		}
		identity += identitySb114.String()
	} else if pageBox != "cropbox" {
		identity += "#b" + pageBox
	}
	return identity
}

func figurePageFromMeta(p *PlacementMeta) (page int, box []float64, pageBox string) {
	if p == nil {
		return 1, nil, ""
	}
	page = max(p.Page, 1)
	if len(p.ViewportBP) != 4 || len(p.SourceBoxBP) != 4 {
		return page, nil, p.PageBox
	}
	if !sameBox(p.ViewportBP, p.SourceBoxBP) {
		return page, p.ViewportBP, p.PageBox
	}
	return page, nil, p.PageBox
}

func quarterTurnsFromMeta(p *PlacementMeta) int {
	if p == nil || p.BadRotate {
		return 0
	}
	degrees := 0.0
	for _, rot := range p.Rotations {
		degrees += float64(math.Atan2(rot[1], rot[0]) * 180 / math.Pi)
	}
	quarters := math.Round(degrees / 90)
	if math.Abs(degrees-float64(quarters*90)) > 1 {
		return 0
	}
	return ((int(quarters) % 4) + 4) % 4
}

// stretchStep is the ratio of the two scales of a picture from one step of its printed proportions to the next: a circle a tenth wider than
// high is still seen as one.
const stretchStep = 1.25

// stretchSteps tells how far the picture is printed wider (above 0) or higher (below 0) than its file is: \includegraphics with a width and a
// height of its own makes an ellipse of a circle, and a description of the circle is no longer right.
func stretchSteps(matrix []any) int {
	if len(matrix) != 6 {
		return 0
	}
	m := geometry.Numbers(matrix, 6)
	across, down := math.Hypot(m[0], m[1]), math.Hypot(m[2], m[3])
	if across == 0 || down == 0 {
		return 0
	}
	return int(math.Round(float64(math.Log(across/down) / math.Log(stretchStep))))
}

func sameBox(first, second []float64) bool {
	for index := range first {
		if geometry.BPToSP(first[index]) != geometry.BPToSP(second[index]) {
			return false
		}
	}
	return true
}

// Place is one inclusion of a figure: the source file and line the conversion recorded.
type Place struct {
	File       string
	Line       int
	Described  bool
	Provenance string // origin of the description at this occurrence
}

// GroupFigures gives a file one form while retaining each placement's
// context. Prefer the first use needing a sidecar over uses with source text.
func GroupFigures(occurrences []*Figure) []*Figure {
	type key struct {
		file, name string
		whole      bool
	}
	byFile := map[key][]*Figure{}
	var order []key
	for _, f := range occurrences {
		k := key{f.File, f.Key, f.whole}
		if _, found := byFile[k]; !found {
			order = append(order, k)
		}
		byFile[k] = append(byFile[k], f)
	}
	groups := make([]*Figure, 0, len(order))
	for _, k := range order {
		uses := byFile[k]
		if len(uses) == 1 {
			groups = append(groups, uses[0])
			continue
		}
		group := *decisionUse(uses)
		group.Uses = uses
		group.IDs, group.Floats, group.Places = nil, nil, nil
		for _, f := range uses {
			group.IDs = append(group.IDs, f.IDs...)
			group.Places = append(group.Places, f.Places...)
			for _, id := range f.Floats {
				if !slices.Contains(group.Floats, id) {
					group.Floats = append(group.Floats, id)
				}
			}
		}
		groups = append(groups, &group)
	}
	return groups
}

func decisionUse(uses []*Figure) *Figure {
	selected := uses[0]
	for _, use := range uses {
		if !use.FromSource() && !use.FromMacro() {
			if use.InferredDecoration() {
				selected = use
				continue
			}
			return use
		}
		if selected.FromSource() && use.FromMacro() {
			selected = use
		}
	}
	return selected
}

// DecisionUse is the occurrence shown in this file's review fields.
func (f *Figure) DecisionUse() *Figure {
	if len(f.Uses) == 0 {
		return f
	}
	return decisionUse(f.Uses)
}

// MixedViews reports whether one decision would cover different pictures.
// A direct source alternative is protected even after model text is approved.
func (f *Figure) MixedViews() bool {
	for _, use := range f.Uses {
		if !use.FromSource() && (use.Identity() != f.Identity() || use.DisplaySHA256 != f.DisplaySHA256) {
			return true
		}
	}
	return false
}

func nameFigures(figures []*Figure) {
	// A full name needed to distinguish plot.png from plot.svg may itself
	// be the stem of plot.png.svg. Reserve those names transitively.
	byStem := map[string][]string{}
	keys := map[string]string{}
	for _, figure := range figures {
		if _, seen := keys[figure.File]; !seen {
			key := stem(figure.File)
			keys[figure.File] = key
			byStem[key] = append(byStem[key], figure.File)
		}
	}
	var conflicts []string
	for _, files := range byStem {
		if len(files) > 1 {
			conflicts = append(conflicts, files...)
		}
	}
	for len(conflicts) > 0 {
		file := conflicts[0]
		conflicts = conflicts[1:]
		full := path.Base(file)
		if keys[file] != full {
			keys[file] = full
			conflicts = append(conflicts, byStem[full]...)
		}
	}
	for _, figure := range figures {
		figure.Key = keys[figure.File]
	}
}

func stem(file string) string {
	base := path.Base(file)
	return strings.TrimSuffix(base, path.Ext(base))
}

// contextReader finds a figure's caption and the text around it from typed document nodes.
type contextReader struct {
	panelCells map[string][][]DocSpan
	nodes      map[string]DocNode
	parents    map[string]string
	order      []string
}

func newTypedContextReader(nodes map[string]DocNode, order []string) *contextReader {
	reader := &contextReader{nodes: nodes, parents: map[string]string{}, order: order}
	for id, node := range nodes {
		for _, child := range node.Children {
			reader.parents[child] = id
		}
	}
	return reader
}

func (r *contextReader) describe(block string) (caption string, citations []string) {
	float := r.enclosing(block, "figure_float")
	if float == "" {
		return "", []string{clipWindow(r.before(block, map[string]bool{block: true}))}
	}
	inside := r.descendants(float)
	found, targets := r.pictureScope(float, block)
	if found != "" {
		caption = r.text(found)
	}
	citations = r.windows(inside, targets)
	if len(citations) == 0 {
		citations = append(citations, clipWindow(r.before(float, inside)))
	}
	return clip(caption), citations
}

// floats are the figure floats around a block, innermost first.
func (r *contextReader) floats(id string) []string {
	found := []string{}
	for seen := 0; id != "" && seen < 1000; seen++ {
		if r.nodes[id].Type == "figure_float" {
			found = append(found, id)
		}
		id = r.parents[id]
	}
	return found
}

func (r *contextReader) enclosing(id, kind string) string {
	for seen := 0; id != "" && seen < 1000; seen++ {
		if r.nodes[id].Type == kind {
			return id
		}
		id = r.parents[id]
	}
	return ""
}

// Keep the whole float out of citation windows, but take the caption,
// panel numbers and reference targets only from this picture's group.
func (r *contextReader) pictureScope(float, block string) (string, map[string]bool) {
	children := r.nodes[float].Children
	groups := figures.CaptionGroups(children, func(id string) bool { return r.nodes[id].Type == "float_caption" })
	if groups == nil {
		return "", r.descendants(float)
	}
	child := block
	for steps := 0; steps < len(r.nodes) && r.parents[child] != float && child != ""; steps++ {
		child = r.parents[child]
	}
	caption := groups[child]
	if caption == "" {
		return "", r.descendants(block)
	}
	inside := map[string]bool{}
	for _, id := range children {
		if groups[id] == caption {
			maps.Copy(inside, r.descendants(id))
		}
	}
	inside[float] = true
	return caption, inside
}

func (r *contextReader) descendants(id string) map[string]bool {
	found := map[string]bool{id: true}
	pending := []string{id}
	for len(pending) > 0 {
		next := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		for _, name := range r.nodes[next].Children {
			if !found[name] {
				found[name] = true
				pending = append(pending, name)
			}
		}
	}
	return found
}

const (
	markOpen  = '\u0000'
	markClose = '\u0001'
)

type citationBlock struct {
	start, end int
	marks      [][2]int
}

func (r *contextReader) windows(inside, targets map[string]bool) []string {
	stream, blocks := r.citationStream(inside, targets)
	found := []string{}
	for _, block := range blocks {
		if len(block.marks) == 0 {
			continue
		}
		if len(found) == citingLimit {
			break
		}
		found = append(found, clipWindow(cutWindow(stream, blocks, block)))
	}
	return found
}

func (r *contextReader) citationStream(inside, targets map[string]bool) ([]rune, []citationBlock) {
	stream := []rune{}
	blocks := []citationBlock{}
	for _, id := range r.order {
		if inside[id] {
			continue
		}
		clean, marks := normalizeRunes(r.markedText(id, targets))
		if len(clean) == 0 {
			continue
		}
		if len(stream) > 0 {
			stream = append(stream, '\n', '\n')
		}
		block := citationBlock{start: len(stream)}
		stream = append(stream, clean...)
		block.end = len(stream)
		for _, mark := range marks {
			block.marks = append(block.marks, [2]int{block.start + mark[0], block.start + mark[1]})
		}
		blocks = append(blocks, block)
	}
	return stream, blocks
}

func (r *contextReader) markedText(id string, targets map[string]bool) []rune {
	node := r.nodes[id]
	out := []rune{}
	for _, span := range node.Content {
		if span.Type == "reference" && span.Target != "" && targets[span.Target] {
			out = append(out, markOpen)
			out = append(out, r.rawSpan(span)...)
			out = append(out, markClose)
			continue
		}
		out = append(out, r.rawSpan(span)...)
	}
	for _, name := range node.Children {
		if r.nodes[name].Type == "math" {
			continue
		}
		out = append(out, ' ')
		out = append(out, []rune(r.text(name))...)
	}
	return out
}

func normalizeRunes(raw []rune) ([]rune, [][2]int) {
	clean := []rune{}
	marks := [][2]int{}
	open, start, space := false, -1, false
	for _, char := range raw {
		switch char {
		case markOpen:
			open, start = true, -1
			continue
		case markClose:
			if open && start >= 0 {
				marks = append(marks, [2]int{start, len(clean)})
			}
			open = false
			continue
		}
		if unicode.IsSpace(char) {
			space = true
			continue
		}
		if space && len(clean) > 0 && !strings.ContainsRune(".,;:!?)", char) {
			clean = append(clean, ' ')
		}
		space = false
		if open && start < 0 {
			start = len(clean)
		}
		clean = append(clean, char)
	}
	return clean, marks
}

func cutWindow(stream []rune, blocks []citationBlock, block citationBlock) string {
	first := block.marks[0]
	start := max(first[0]-citationHalf, 0)
	end := min(first[1]+citationHalf, len(stream))
	start = sentenceStart(stream, blocks, start)
	end = sentenceEnd(stream, blocks, end)
	if open, _ := formulaAround(stream, start); open >= 0 && open < start {
		start = open
	}
	if _, shut := formulaAround(stream, end); shut >= end {
		end = shut + 1
	}
	if end-start > windowLimit {
		space := max(windowLimit-(first[1]-first[0]), 0)
		if left := first[0] - start; left > space/2 {
			start = first[0] - space/2
		}
		end = min(start+windowLimit, len(stream))
		if end < first[1] {
			end = first[1]
			start = max(end-windowLimit, 0)
		}
		start, end = outsideFormulas(stream, start, end)
	}
	return markWindow(stream, start, min(end, len(stream)), block.marks)
}

func outsideFormulas(stream []rune, start, end int) (int, int) {
	if _, shut := formulaAround(stream, start); shut >= start {
		start = min(shut+1, end)
	}
	if open, _ := formulaAround(stream, end); open >= 0 && open < end {
		end = max(open, start)
	}
	return start, end
}

func sentenceStart(stream []rune, blocks []citationBlock, pos int) int {
	start := 0
	for _, block := range blocks {
		if block.start > pos {
			break
		}
		start = max(start, block.start)
	}
	for i := 0; i < pos && i < len(stream); i++ {
		if !sentenceEndAt(stream, i) {
			continue
		}
		next := i + 1
		for next < len(stream) && unicode.IsSpace(stream[next]) {
			next++
		}
		if next <= pos {
			start = max(start, next)
		}
	}
	return start
}

func sentenceEnd(stream []rune, blocks []citationBlock, pos int) int {
	end := len(stream)
	for _, block := range blocks {
		if block.end >= pos {
			end = min(end, block.end)
		}
	}
	for i := pos; i < len(stream) && i < end; i++ {
		if sentenceEndAt(stream, i) {
			end = i + 1
			break
		}
	}
	return end
}

func sentenceEndAt(stream []rune, i int) bool {
	if !strings.ContainsRune("?!.", stream[i]) {
		return false
	}
	return i+1 == len(stream) || stream[i+1] == ' ' || stream[i+1] == '\n'
}

func formulaAround(stream []rune, pos int) (int, int) {
	for i := 0; i < len(stream); i++ {
		if stream[i] != '$' || escaped(stream, i) {
			continue
		}
		shut := i + 1
		for shut < len(stream) && (stream[shut] != '$' || escaped(stream, shut)) {
			shut++
		}
		if shut >= len(stream) {
			return -1, -1
		}
		if i < pos && pos <= shut {
			return i, shut
		}
		i = shut
	}
	return -1, -1
}

func escaped(stream []rune, i int) bool {
	return i > 0 && stream[i-1] == '\\'
}

func markWindow(stream []rune, start, end int, marks [][2]int) string {
	opens, closes := map[int]bool{}, map[int]bool{}
	for _, mark := range marks {
		if mark[0] >= start && mark[1] <= end {
			opens[mark[0]], closes[mark[1]] = true, true
		}
	}
	var out strings.Builder
	for i := start; i < end; i++ {
		if opens[i] {
			out.WriteString("→")
		}
		out.WriteRune(stream[i])
		if closes[i+1] {
			out.WriteString("←")
		}
	}
	return strings.TrimSpace(out.String())
}

func (r *contextReader) before(id string, skip map[string]bool) string {
	last := ""
	for _, block := range r.order {
		if block == id || skip[block] {
			return last
		}
		if r.nodes[block].Type == "paragraph" {
			last = r.text(block)
		}
	}
	return last
}

func (r *contextReader) text(id string) string {
	var out strings.Builder
	r.write(&out, id, 0)
	return strings.TrimSpace(beforePunctuation.ReplaceAllString(fold.SqueezeASCIISpace(out.String(), " "), "$1"))
}

func (r *contextReader) write(out *strings.Builder, id string, depth int) {
	node, ok := r.nodes[id]
	if depth > 50 || !ok {
		return
	}
	for _, span := range node.Content {
		out.WriteString(string(r.rawSpan(span)))
	}
	for _, name := range node.Children {
		if r.nodes[name].Type != "math" {
			out.WriteString(" ")
			r.write(out, name, depth+1)
		}
	}
}

func (r *contextReader) rawSpan(span DocSpan) []rune {
	if span.Type == "math" {
		mathNode := r.nodes[span.MathNode]
		if mathNode.TexText != "" && mathNode.TexStatus == "verified" {
			return []rune(" $" + mathNode.TexText + "$ ")
		}
		return []rune(" [formula] ")
	}
	if span.Text != "" {
		return []rune(span.Text)
	}
	return nil
}

func clip(text string) string { return clipTo(text, contextLimit) }

func clipWindow(text string) string { return clipTo(text, windowLimit) }

func clipTo(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit]) + " …"
}
