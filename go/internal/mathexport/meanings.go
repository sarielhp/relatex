package mathexport

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"

	"github.com/sarielhp/relatex/internal/mathintent"
)

// Meaning statuses for drafted intent decisions.
const (
	MeaningDrafted   = "drafted"
	MeaningConfirmed = "confirmed"
	MeaningCorrected = "corrected"
	MeaningRejected  = "rejected"
)

// Meaning fates returned by MeaningFate.
const (
	MeaningApplied = "applied"
	MeaningHeld    = "held"
	MeaningSkipped = "skipped"
	MeaningDropped = "dropped"
)

// MeaningDraft is one drafted intent decision for a formula.
type MeaningDraft struct {
	Formula    string             `json:"formula"`
	Concept    mathintent.Concept `json:"concept"`
	Node       string             `json:"node"`
	Args       []string           `json:"args"`
	Confidence string             `json:"confidence"`
	Evidence   string             `json:"evidence"`
	Status     string             `json:"status"`
	Model      string             `json:"model,omitempty"`
	Prompt     string             `json:"prompt,omitempty"`
	Drafted    string             `json:"drafted,omitempty"`
	TeX        string             `json:"tex,omitempty"`
	// Open: the part has other likely suggestions, so this draft waits for the author.
	Open bool `json:"-"`
	// Superseded: the author gave the part another meaning.
	Superseded bool `json:"-"`
}

// MeaningHash returns the hex SHA-256 of root's serialized formula.
func MeaningHash(root *Node) string {
	sum := sha256.Sum256([]byte(root.String()))
	return hex.EncodeToString(sum[:])
}

// MeaningReport summarizes what a meaning pass did with a batch of drafts. Corrected is the part
// of Confirmed with status corrected, and Rejected the part of Skipped with status rejected.
type MeaningReport struct {
	Applied, Confirmed, Unreviewed, Held, Skipped, Stale, Dropped int
	Corrected, Rejected                                           int
	written                                                       map[*Node]bool
	argNodes                                                      map[*Node]bool
	outcomes                                                      []meaningOutcome
	rows                                                          meaningRows
}

type meaningKind int

const (
	meaningStaleKind meaningKind = iota
	meaningSkippedKind
	meaningHeldKind
	meaningDroppedKind
	meaningAppliedKind
)

// ApplyMeaningsHashed applies the drafts to root in order, mutating root in place. Core and
// Extended vocabulary concepts are applied; an unknown concept is dropped.
func ApplyMeaningsHashed(root *Node, hash string, drafts []MeaningDraft) MeaningReport {
	return applyMeanings(root, hash, drafts)
}

// meaningTarget is the node and arguments one draft names, found before any draft is applied: a
// draft's paths are those of the collector's formula, and applying another adds rows to it.
type meaningTarget struct {
	node *Node
	args []*Node
	ok   bool
}

// meaningRows maps a row of the collector's formula to the new row around it that carries its
// intent or argument name.
type meaningRows map[*Node]*Node

// of is the node that stands for node now: the new row around it, if any.
func (r meaningRows) of(node *Node) *Node {
	if row, ok := r[node]; ok {
		return row
	}
	return node
}

// applyMeanings is the shared draft applier.
func applyMeanings(root *Node, hash string, drafts []MeaningDraft) MeaningReport {
	report := MeaningReport{written: map[*Node]bool{}, argNodes: map[*Node]bool{}, rows: meaningRows{}}
	targets := make([]meaningTarget, len(drafts))
	for i, d := range drafts {
		if d.Formula == hash {
			targets[i].node, targets[i].args, targets[i].ok = resolveMeaningTarget(root, d)
		}
	}
	next := 0
	for i, d := range drafts {
		outcome, updated := applyMeaningDraft(d, targets[i], hash, next, &report)
		next = updated
		report.outcomes = append(report.outcomes, outcome)
		report.record(outcome.kind, d.Status)
	}
	return report
}

func (r *MeaningReport) record(kind meaningKind, status string) {
	switch kind {
	case meaningStaleKind:
		r.Stale++
	case meaningSkippedKind:
		r.Skipped++
		if status == MeaningRejected {
			r.Rejected++
		}
	case meaningHeldKind:
		r.Held++
	case meaningDroppedKind:
		r.Dropped++
	case meaningAppliedKind:
		r.Applied++
		if status == MeaningConfirmed || status == MeaningCorrected {
			r.Confirmed++
		}
		if status == MeaningCorrected {
			r.Corrected++
		}
		if status == MeaningDrafted {
			r.Unreviewed++
		}
	}
}

func applyMeaningDraft(d MeaningDraft, target meaningTarget, hash string, next int, report *MeaningReport) (meaningOutcome, int) {
	kind := gateMeaningDraft(d, hash)
	if kind != meaningAppliedKind {
		return meaningOutcome{kind: kind}, next
	}
	if !target.ok || !meaningArityOK(d.Concept, len(target.args)) {
		return meaningOutcome{kind: meaningDroppedKind}, next
	}
	if report.rows.of(target.node).Has("intent") {
		return meaningOutcome{kind: meaningSkippedKind}, next
	}
	return commitMeaningDraft(target.node, target.args, d.Concept, next, report)
}

// MeaningFate reports what the export gate does with a sidecar entry: MeaningApplied,
// MeaningHeld, MeaningSkipped or MeaningDropped. Only applied entries are exported.
func MeaningFate(d MeaningDraft) string {
	return meaningFate(d)
}

// meaningFate is the status and vocabulary gate shared by MeaningFate and ApplyMeaningsHashed.
func meaningFate(d MeaningDraft) string {
	if d.Status == MeaningRejected {
		return MeaningSkipped
	}
	if _, ok := mathintent.Lookup(d.Concept); !ok {
		return MeaningDropped
	}
	switch d.Status {
	case MeaningDrafted:
		if d.Confidence != "high" || d.Superseded {
			return MeaningSkipped
		}
		if d.Open || mathintent.AlwaysConfirm(d.Concept) {
			return MeaningHeld
		}
		return MeaningApplied
	case MeaningConfirmed, MeaningCorrected:
		return MeaningApplied
	default:
		return MeaningDropped
	}
}

func gateMeaningDraft(d MeaningDraft, hash string) meaningKind {
	if d.Formula != hash {
		return meaningStaleKind
	}
	return meaningKindFor(meaningFate(d))
}

func meaningKindFor(fate string) meaningKind {
	switch fate {
	case MeaningApplied:
		return meaningAppliedKind
	case MeaningHeld:
		return meaningHeldKind
	case MeaningSkipped:
		return meaningSkippedKind
	default:
		return meaningDroppedKind
	}
}

func resolveMeaningTarget(root *Node, d MeaningDraft) (*Node, []*Node, bool) {
	node := NodeAt(root, d.Node)
	if node == nil {
		return nil, nil, false
	}
	args := make([]*Node, len(d.Args))
	for i, path := range d.Args {
		if path == "" {
			return nil, nil, false
		}
		arg := NodeAt(node, path)
		if arg == nil {
			return nil, nil, false
		}
		args[i] = arg
	}
	return node, args, true
}

func meaningArityOK(concept mathintent.Concept, count int) bool {
	spec, ok := mathintent.Lookup(concept)
	if !ok {
		return false
	}
	if count < spec.Min {
		return false
	}
	return spec.Max < 0 || count <= spec.Max
}

func commitMeaningDraft(node *Node, args []*Node, concept mathintent.Concept, next int, report *MeaningReport) (meaningOutcome, int) {
	current := make([]*Node, len(args))
	for i, arg := range args {
		current[i] = report.rows.of(arg)
	}
	names, wraps, assigns, updated := planMeaningArgs(current, next)
	intent, err := mathintent.Build(concept, names)
	if err != nil || mathintent.Validate(intent) != nil {
		return meaningOutcome{kind: meaningDroppedKind}, next
	}
	commitMeaningArgs(current, names, wraps, assigns, report)
	written := setMeaningIntent(node, intent, report.rows)
	report.written[written] = true
	return meaningOutcome{kind: meaningAppliedKind, node: written}, updated
}

func planMeaningArgs(args []*Node, next int) ([]string, []bool, []bool, int) {
	names := make([]string, len(args))
	wraps := make([]bool, len(args))
	assigns := make([]bool, len(args))
	planned := make(map[*Node]int, len(args))
	for i, arg := range args {
		if first, ok := planned[arg]; ok {
			names[i] = names[first]
			continue
		}
		planned[arg] = i
		next = planMeaningArg(arg, i, next, names, wraps, assigns)
	}
	return names, wraps, assigns, next
}

func planMeaningArg(arg *Node, index, next int, names []string, wraps, assigns []bool) int {
	if needMeaningWrap(arg) {
		wraps[index] = true
		assigns[index] = true
		next++
		names[index] = meaningArgName(next)
		return next
	}
	if name, ok := arg.Attribute("arg"); ok {
		names[index] = name
		return next
	}
	assigns[index] = true
	next++
	names[index] = meaningArgName(next)
	return next
}

func needMeaningWrap(arg *Node) bool {
	return arg.Name == "mrow" && !arg.Has("intent") && !arg.Has("arg")
}

func meaningArgName(n int) string {
	return "m" + strconv.Itoa(n)
}

func commitMeaningArgs(args []*Node, names []string, wraps, assigns []bool, report *MeaningReport) {
	for i, arg := range args {
		target := arg
		if wraps[i] {
			target = wrap(arg.Parent, arg, arg)
			report.rows[arg] = target
		}
		if assigns[i] {
			target.SetAttribute("arg", names[i])
			report.argNodes[target] = true
		}
	}
}

// setMeaningIntent writes intent on node, or on the new row around it when node is a row: the one an
// earlier draft added, else another.
func setMeaningIntent(node *Node, intent string, rows meaningRows) *Node {
	target := rows.of(node)
	if target == node && node.Name == "mrow" && node.Parent != nil {
		target = wrap(node.Parent, node, node)
		rows[node] = target
	}
	setIntent(target, intent)
	return target
}

// meaningOverride carries what a meaning pass wrote so the author pass can win over it.
type meaningOverride struct {
	intents map[*Node]bool
	args    map[*Node]bool
}

// override returns the author-wins record of the meaning pass, or nil when nothing was written.
func (r *MeaningReport) override() *meaningOverride {
	if len(r.written) == 0 && len(r.argNodes) == 0 {
		return nil
	}
	return &meaningOverride{intents: r.written, args: r.argNodes}
}

// clearBelow removes the meaning-written intents and argument names on node and below, so the
// author's pass writes its own intent and names and no meaning $mN reference survives.
func (o *meaningOverride) clearBelow(node *Node) {
	for intent := range o.intents {
		if intent == node || descendant(intent, node) {
			if intent != node {
				intent.RemoveAttribute("intent")
			}
			delete(o.intents, intent)
		}
	}
	for arg := range o.args {
		if arg == node || descendant(arg, node) {
			arg.RemoveAttribute("arg")
			delete(o.args, arg)
		}
	}
}

// descendant reports whether node lies strictly below ancestor.
func descendant(node, ancestor *Node) bool {
	for parent := node.Parent; parent != nil; parent = parent.Parent {
		if parent == ancestor {
			return true
		}
	}
	return false
}
