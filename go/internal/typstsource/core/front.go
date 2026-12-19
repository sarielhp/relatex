package core

// FrontMatter is what the writer reads of the front-matter construct's state (decision 204: a unit owns its state;
// the others read it through a narrow interface on the Ctx): the abstract's blocks and how its opening prints, the
// front blocks, the paragraphs that only print an author's address, and whether a title or authors print. The
// construct installs its state as Ctx.Front and reads it back as its own type.
type FrontMatter interface {
	// AbstractBlocks and FrontBlocks are the abstract's and the front matter's blocks, in document order.
	AbstractBlocks() []string
	FrontBlocks() []string
	// AbstractBodySize is the abstract's recorded size in pt (0 when no span records one); AbstractHeadingBlock the
	// block that prints its title alone ("" for none); AbstractRunIn whether its title is its first words, run in.
	AbstractBodySize() float64
	AbstractHeadingBlock() string
	AbstractRunIn() bool
	// EmailLine reports whether the paragraph only prints an author's address.
	EmailLine(id string) bool
	// PrintsTitleOrAuthors reports whether the document has title blocks or authors.
	PrintsTitleOrAuthors() bool
}

// noFront is the Ctx's FrontMatter before the construct installs one: no front matter.
type noFront struct{}

func (noFront) AbstractBlocks() []string     { return nil }
func (noFront) FrontBlocks() []string        { return nil }
func (noFront) AbstractBodySize() float64    { return 0 }
func (noFront) AbstractHeadingBlock() string { return "" }
func (noFront) AbstractRunIn() bool          { return false }
func (noFront) EmailLine(string) bool        { return false }
func (noFront) PrintsTitleOrAuthors() bool   { return false }

// WrittenNotes records the footnotes written in this pass, so the front matter writes an uncalled note only once.
type WrittenNotes struct {
	written map[string]bool
}

// Reset forgets every note (a pass starts).
func (n *WrittenNotes) Reset() { n.written = map[string]bool{} }

// Mark records the note as written.
func (n *WrittenNotes) Mark(id string) { n.written[id] = true }

// Written reports whether the note was written in this pass.
func (n *WrittenNotes) Written(id string) bool { return n.written[id] }
