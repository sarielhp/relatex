package figdesc

import (
	"math"
	"path"
	"regexp"
	"strconv"
	"strings"
	"unicode"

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
	Key    string // the sidecar's name for it: its file in figs/ without the extension
	File   string // the displayed file, relative to the export: figs/disk.svg
	SHA256 string // the bytes the author included (the original), else the displayed file's
	Page   int    // the page of that file the figure shows, 1-based; 1 when the placement names none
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

	hasSpan    bool
	meta       ImageSpanMeta
	rawSpan    map[string]any
	rawDoc     map[string]any
	complexity *Complexity
}

// Identity is what identifies the picture for caching and draft reuse (decision 123).
func (f *Figure) Identity() string {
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

func nameFigures(figures []*Figure) {
	stems := map[string]int{}
	for _, figure := range figures {
		stems[stem(figure.File)]++
	}
	for _, figure := range figures {
		figure.Key = stem(figure.File)
		if stems[figure.Key] > 1 {
			figure.Key = path.Base(figure.File)
		}
	}
}

func stem(file string) string {
	base := path.Base(file)
	return strings.TrimSuffix(base, path.Ext(base))
}

// contextReader finds a figure's caption and the text around it from typed document nodes.
type contextReader struct {
	nodes   map[string]DocNode
	parents map[string]string
	order   []string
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
	if found := r.firstOfType(float, "float_caption", 0); found != "" {
		caption = r.text(found)
	}
	citations = r.windows(inside)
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

func (r *contextReader) firstOfType(id, kind string, depth int) string {
	if depth > 50 {
		return ""
	}
	for _, name := range r.nodes[id].Children {
		if r.nodes[name].Type == kind {
			return name
		}
		if found := r.firstOfType(name, kind, depth+1); found != "" {
			return found
		}
	}
	return ""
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

func (r *contextReader) windows(inside map[string]bool) []string {
	stream, blocks := r.citationStream(inside)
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

func (r *contextReader) citationStream(inside map[string]bool) ([]rune, []citationBlock) {
	stream := []rune{}
	blocks := []citationBlock{}
	for _, id := range r.order {
		if inside[id] {
			continue
		}
		clean, marks := normalizeRunes(r.markedText(id, inside))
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
