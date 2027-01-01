// Package notes resolves native footnote links and partitions retained content into the main text
// and the notes, without sorting it. It began as the Go port of Relatex::NoteEvidence; since
// decision 196 the Ruby class only applies the split TeX recorded (NoteRecords) and validates the
// records, and the notes check (NotesObserved) judges the product against what TeX printed.
package notes

import (
	"fmt"
	"regexp"
	"slices"

	"github.com/sarielhp/relatex/internal/area/floats"
	"github.com/sarielhp/relatex/internal/evidence"
	"github.com/sarielhp/relatex/internal/omap"
	"github.com/sarielhp/relatex/internal/printtree"
	"github.com/sarielhp/relatex/internal/records"
	"github.com/sarielhp/relatex/internal/structure"
)

const source = "latex-lab-footnote-sockets"

// marginNumber is the number of a margin note (\marginpar): a body with no call.
const marginNumber = "marginpar"

const rubySpace = " \t\n\v\f\r\x00"

// \thefootnote left unexpanded is \let to \relax (\let\thefootnote\relax\footnotetext{...}): no mark.
var unmarkedNumbers = []string{"", `\@thefnmark`, `\relax`, `\thefootnote`, marginNumber}

// hskipMark is a mark that is only glue: AASTeX sets its \email and \altaffiliation notes
// behind a \hskip -12pt, which prints no mark.
var hskipMark = regexp.MustCompile(`^\\hskip\s*[-+]?[0-9.]+\s*[a-z]{2}(?:$|[^a-zA-Z])`)

// degradable: the note is complete and linked; only its printed mark or its call is unverified.
var degradable = []string{"footnote_call_number_mismatch", "footnote_body_number_mismatch", "footnote_body_without_call", "footnote_body_untreed",
	"footnote_title_note", "unresolved_footnote_call", "footnote_body_unshipped"}

// LookupError signals a missing key in a note/owner/context table.
type LookupError struct {
	Key any
}

func (e LookupError) Error() string { return fmt.Sprintf("key not found: %v", e.Key) }

// ContextRec is one typed context record from the collector stream.
type ContextRec struct {
	Seq, Entity, Parent, BoxEntity int64
	Role                           string
	HasBox                         bool
	ValidEntity, ValidParent       bool
}

// OwnerRec is one typed flow_candidate record from the collector stream.
type OwnerRec struct {
	Owner, Seq, Entity, BoxEntity int64
	HasBox, HasEntity             bool
}

// MarkRec is one typed note_mark diagnostic record.
type MarkRec struct {
	Seq, Mark     int64
	Source        string
	Number, Label string
	Printed       *evidence.Printed
	Valid         bool
}

// BodyRec is one typed note_body diagnostic record.
type BodyRec struct {
	Seq, Note, Entity, Parent int64
	Source, Number            string
	Marks                     []int64
	Title                     bool
	Printed                   *evidence.Printed
	Valid, ValidMarks         bool
	ValidNote, ValidEntity    bool
	ValidParent               bool
}

// LabelRec is one typed label record.
type LabelRec struct {
	Name, Number string
	Entity       int64
}

// MathRec is one typed math record.
type MathRec struct {
	Formula int64
	MathML  string
}

// StreamData holds all typed stream inputs needed by Notes.
type StreamData struct {
	Protocol, Adapter          string
	NotesEnabled, ListsEnabled bool
	Contexts                   []ContextRec
	Owners                     []OwnerRec
	Marks                      []MarkRec
	Bodies                     []BodyRec
	Labels                     []LabelRec
	Maths                      []MathRec
	FloatDiagnostics           []structure.DiagnosticRecord
	Frames                     []records.Frame
	Parts                      []records.BlockPart
}

// Span is one typed inline span inside a Block.
type Span struct {
	Type, Text, ID, TargetBlock string
	Style                       StyleRef
	HasStyle                    bool
	Note, Mark, Formula         int64
	HasNote, HasMark            bool
	Occurrence                  string
	HasOccurrence               bool
	CallOwner                   int64
	HasCallOwner                bool
	ReplacedWithText            bool
	LinkedTyped                 bool
	inputIndex                  int
}

// Block is one typed block passed to ProjectTyped.
type Block struct {
	ID, Type      string
	Entity, Owner int64
	HasOwner      bool
	Content       []*Span
	inputIndex    int
}

// Label is one extracted note label.
type Label struct {
	Block, Text   string
	Style         StyleRef
	HasStyle      bool
	Occurrence    string
	HasOccurrence bool
}

// Callsite is one resolved footnote call site.
type Callsite struct {
	ID, Block string
	Mark      int64
}

// Diagnostic is one note diagnostic entry.
type Diagnostic struct {
	Code    string
	Mark    int64
	HasMark bool
	Note    int64
	HasNote bool
}

// NoteReport is one retained note in the projected Report.
type NoteReport struct {
	ID, Entity, Parent int64
	Number             string
	HasNumber          bool
	Blocks             []*Block
	Labels             []Label
	Callsites          []Callsite
	Structure          structure.Result
}

// Report is the typed result of ProjectTyped.
type Report struct {
	Status         string
	Notes          []NoteReport
	DiscardedNotes []int64
	DiscardedMarks []int64
	Diagnostics    []Diagnostic
}

// view is one note body's projection during ProjectTyped.
type view struct {
	id, entity, parent int64
	number             string
	hasNumber          bool
	body               BodyRec
	blocks             []*Block
	labels             []Label
	callsites          []Callsite
	structure          structure.Result
}

// Notes is NoteEvidence.
type Notes struct {
	data        StreamData
	contexts    map[int64]ContextRec
	depth       map[int64]int64
	marks       *omap.Map[int64, MarkRec]
	bodies      *omap.Map[int64, BodyRec]
	entities    map[int64]int64
	links       map[int64]int64
	diagnostics []Diagnostic
	callCount   int
	typedMarks  int64
	printed     map[string]int64
	owners      map[int64]OwnerRec
	views       *omap.Map[int64, *view]
	mainBlocks  []*Block
	formulaText map[int64]string
	callOwners  map[*Span]int64
	// printedMarks are the marks the blocks print.
	printedMarks map[int64]bool
	membership   *Membership
	untreed      map[int64]bool
	floats       *floats.Floats
}

// NewTyped constructs Notes from typed StreamData and print-tree entities.
func NewTyped(data StreamData, tree []printtree.Entity) (*Notes, error) {
	if !data.NotesEnabled {
		return nil, failError("Notes require their declared extension")
	}
	n := &Notes{
		data:     cloneStream(data),
		contexts: map[int64]ContextRec{0: {Role: "document", Parent: 0, ValidEntity: true, ValidParent: true}},
		depth:    map[int64]int64{0: 0},
		marks:    omap.New[int64, MarkRec](),
		bodies:   omap.New[int64, BodyRec](),
		entities: map[int64]int64{},
		links:    map[int64]int64{},
		owners:   map[int64]OwnerRec{},
	}
	for _, ctx := range data.Contexts {
		if err := n.addContext(ctx); err != nil {
			return nil, err
		}
	}
	for _, owner := range data.Owners {
		n.owners[owner.Owner] = owner
	}
	if err := n.inventory(); err != nil {
		return nil, err
	}
	n.membership = n.treeMembership(tree)
	n.floats = floats.New(cloneTree(tree), structure.ContextBoxesTyped(toStructureContexts(data.Contexts)))
	return n, nil
}

// CallOwnerTyped records the flow owner that printed a call-site span.
func (n *Notes) CallOwnerTyped(span *Span, owner int64) {
	if n.callOwners == nil {
		n.callOwners = map[*Span]int64{}
	}
	n.callOwners[span] = owner
}

// NoteOfContext returns the note a context belongs to, by the print tree.
func (n *Notes) NoteOfContext(entity int64) (int64, bool) {
	return n.membership.NoteOfContext(entity)
}

// NoteOfOwner returns the note a flow owner belongs to: by box entity if set, else by context.
func (n *Notes) NoteOfOwner(owner OwnerRec) (int64, bool) {
	if owner.HasBox {
		return n.membership.NoteOfBox(owner.BoxEntity)
	}
	return n.membership.NoteOfContext(owner.Entity)
}

// IsUntreedContext reports whether entity is the footnote context of an untreed note body.
func (n *Notes) IsUntreedContext(entity int64) bool {
	note, frame := n.entities[entity]
	return frame && n.untreed[note]
}

// MainBlocksTyped returns the main-text blocks after ProjectTyped.
func (n *Notes) MainBlocksTyped() []*Block { return n.mainBlocks }

// ProjectTyped works on copies of blocks and spans and retains their input indexes.
func (n *Notes) ProjectTyped(input []*Block) (Report, error) {
	blocks, callOwners := n.copyBlocks(input)
	n.views = omap.New[int64, *view]()
	n.printed = nil
	n.bodies.Each(func(id int64, body BodyRec) {
		n.views.Set(id, &view{
			id: id, entity: body.Entity, parent: body.Parent,
			number: body.Number, hasNumber: true, body: body,
		})
	})
	if err := n.partitionBlocks(blocks); err != nil {
		return Report{}, err
	}
	n.splitPrintedLabels()
	n.printedMarks = marksPrinted(blocks)
	called := map[int64]bool{}
	for _, block := range blocks {
		n.dropRepeatedMark(block, called)
		if err := n.resolveCallsites(block, callOwners); err != nil {
			return Report{}, err
		}
	}
	if err := n.linkTypedMarks(blocks); err != nil {
		return Report{}, err
	}
	return n.finalizeReport()
}

func (n *Notes) finalizeReport() (Report, error) {
	retained := []*view{}
	n.views.Each(func(_ int64, v *view) {
		// A body whose insert never reaches the page has no blocks, but a call that printed still targets it: keep the
		// empty note so the call is not lost (an unshipped body's note, notes_checks.go).
		if len(v.blocks) > 0 || len(v.callsites) > 0 {
			retained = append(retained, v)
		}
	})
	used := []int64{}
	retainedIDs := []int64{}
	notesList := make([]NoteReport, 0, len(retained))
	for _, v := range retained {
		if err := n.validateBody(v); err != nil {
			return Report{}, err
		}
		printNumber(v)
		retainedIDs = append(retainedIDs, v.id)
		notesList = append(notesList, NoteReport{
			ID: v.id, Entity: v.entity, Parent: v.parent,
			Number: v.number, HasNumber: v.hasNumber,
			Blocks: v.blocks, Labels: v.labels, Callsites: v.callsites,
			Structure: v.structure,
		})
		for _, call := range v.callsites {
			used = append(used, call.Mark)
		}
	}
	status := "verified"
	for _, diag := range n.diagnostics {
		if !slices.Contains(degradable, diag.Code) {
			status = "unresolved"
			break
		}
	}
	return Report{
		Status:         status,
		Notes:          notesList,
		DiscardedNotes: withoutIDs(n.bodies.Keys(), retainedIDs),
		DiscardedMarks: withoutIDs(n.marks.Keys(), used),
		Diagnostics:    slices.Clone(n.diagnostics),
	}, nil
}

func withoutIDs(keys, removed []int64) []int64 {
	result := []int64{}
	for _, key := range keys {
		if !slices.Contains(removed, key) {
			result = append(result, key)
		}
	}
	return result
}

func (n *Notes) partitionBlocks(blocks []*Block) error {
	n.mainBlocks = []*Block{}
	for _, block := range blocks {
		if block == nil {
			return failError("missing note projection block")
		}
		note, hasNote := n.blockNote(block)
		if hasNote {
			v, err := n.view(note)
			if err != nil {
				return err
			}
			v.blocks = append(v.blocks, block)
		} else {
			n.mainBlocks = append(n.mainBlocks, block)
		}
		if err := n.collectLabels(block, note, hasNote); err != nil {
			return err
		}
	}
	return nil
}

func (n *Notes) blockNote(block *Block) (int64, bool) {
	if block.HasOwner {
		if owner, ok := n.owners[block.Owner]; ok && owner.HasBox {
			return n.NoteOfOwner(owner)
		}
	}
	return n.NoteOfContext(block.Entity)
}

func (n *Notes) view(note int64) (*view, error) {
	v, ok := n.views.Get(note)
	if !ok {
		return nil, LookupError{Key: note}
	}
	return v, nil
}

func (n *Notes) body(note int64) (BodyRec, error) {
	body, ok := n.bodies.Get(note)
	if !ok {
		return BodyRec{}, LookupError{Key: note}
	}
	return body, nil
}

func (n *Notes) ownerOf(id int64, hasOwner bool) (OwnerRec, error) {
	if !hasOwner {
		return OwnerRec{}, LookupError{Key: "owner"}
	}
	owner, ok := n.owners[id]
	if !ok {
		return OwnerRec{}, LookupError{Key: id}
	}
	return owner, nil
}

func (n *Notes) addContext(ctx ContextRec) error {
	_, seen := n.contexts[ctx.Entity]
	parentCtx, known := n.contexts[ctx.Parent]
	if !(ctx.ValidEntity && ctx.Entity > 0 && !seen && ctx.ValidParent && known && parentCtx.Role != "paragraph") {
		return failError("Invalid note context ancestry")
	}
	n.depth[ctx.Entity] = n.depth[ctx.Parent] + 1
	if n.depth[ctx.Entity] > 64 {
		return failError("Note context depth limit")
	}
	n.contexts[ctx.Entity] = ctx
	return nil
}

func (n *Notes) inventory() error {
	expectedSource := source
	if n.data.Adapter == "external" {
		expectedSource = "ordinary-footnote-hooks"
	}
	for _, mark := range n.data.Marks {
		if !mark.Valid || mark.Source != expectedSource {
			return failError("Invalid native footnote provenance")
		}
		if mark.Mark <= 0 || n.marks.Has(mark.Mark) {
			return failError("Invalid or duplicate footnote mark identity")
		}
		n.marks.Set(mark.Mark, mark)
	}
	for _, body := range n.data.Bodies {
		if err := n.addBody(body, expectedSource); err != nil {
			return err
		}
	}
	n.returnTitleMarks()
	var linkErr error
	n.bodies.Each(func(id int64, body BodyRec) {
		if linkErr != nil {
			return
		}
		for _, mark := range body.Marks {
			markRec, ok := n.marks.Get(mark)
			_, linked := n.links[mark]
			if !ok || markRec.Seq >= body.Seq || linked {
				linkErr = failError("Dangling, premature, or multiply owned native footnote mark")
				return
			}
			n.links[mark] = id
		}
	})
	return linkErr
}

func (n *Notes) addBody(body BodyRec, expectedSource string) error {
	if !body.Valid || body.Source != expectedSource {
		return failError("Invalid native footnote provenance")
	}
	ctx, known := n.contexts[body.Entity]
	_, seenEntity := n.entities[body.Entity]
	valid := body.ValidNote && body.Note > 0 && !n.bodies.Has(body.Note) &&
		body.ValidEntity && !seenEntity && known &&
		ctx.Role == "footnote" && body.ValidParent && ctx.Parent == body.Parent &&
		ctx.Seq < body.Seq && body.ValidMarks && validMarkIDs(body.Marks)
	if !valid {
		return failError("Invalid or duplicate native footnote body")
	}
	n.bodies.Set(body.Note, body)
	n.entities[body.Entity] = body.Note
	return nil
}
