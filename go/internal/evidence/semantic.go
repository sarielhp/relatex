package evidence

import (
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

var semanticKinds = map[string]string{
	"heading_context": "heading", "theorem_context": "theorem",
	"equation_context": "equation", "float_context": "float",
}

// SemanticFields holds the optional attributes of a semantic context.
type SemanticFields struct {
	Counter         *string
	Level           *int64
	Runin           *bool
	Environment     *string
	Title           *string
	Numbered        *bool
	CounterRegister *int64
	BeamerBlock     *string
	Untitled        *bool
	Category        *string
	Starred         *bool
	wire            semanticJSON
}

func (f SemanticFields) cloneForKind(kind string) SemanticFields {
	var fields SemanticFields
	wire := &fields.wire
	switch kind {
	case "heading":
		fields.Counter = cloneSemanticField(f.Counter, "counter", f.wire, wire)
		fields.Level = cloneSemanticField(f.Level, "level", f.wire, wire)
		fields.Runin = cloneSemanticField(f.Runin, "runin", f.wire, wire)
	case "theorem":
		fields.Environment = cloneSemanticField(f.Environment, "environment", f.wire, wire)
		fields.Title = cloneSemanticField(f.Title, "title", f.wire, wire)
		fields.Counter = cloneSemanticField(f.Counter, "counter", f.wire, wire)
		fields.Numbered = cloneSemanticField(f.Numbered, "numbered", f.wire, wire)
		fields.CounterRegister = cloneSemanticField(f.CounterRegister, "counter_register", f.wire, wire)
		fields.BeamerBlock = cloneSemanticField(f.BeamerBlock, "beamer_block", f.wire, wire)
		fields.Untitled = cloneSemanticField(f.Untitled, "untitled", f.wire, wire)
	case "equation":
		fields.Environment = cloneSemanticField(f.Environment, "environment", f.wire, wire)
	case "float":
		fields.Category = cloneSemanticField(f.Category, "category", f.wire, wire)
		fields.Starred = cloneSemanticField(f.Starred, "starred", f.wire, wire)
	}
	return fields
}

func cloneSemanticField[T string | int64 | bool](value *T, key string, from semanticJSON, to *semanticJSON) *T {
	if other, present := from.other[key]; present {
		if to.other == nil {
			to.other = map[string]any{}
		}
		to.other[key] = other
	}
	if value == nil {
		return nil
	}
	return new(*value)
}

// SemanticRecord is one typed context record carrying semantic attributes.
type SemanticRecord struct {
	Code   string
	Entity int64
	Fields SemanticFields
}

// SemanticEntry is one typed entry of a semantic report.
type SemanticEntry struct {
	Kind             string
	Entity           int64
	Fields           SemanticFields
	PrintedNumber    string
	HasPrintedNumber bool
	PrintedHead      string
	HasPrintedHead   bool
}

// SemanticReportResult indexes the first observed context or caption by entity.
type SemanticReportResult map[string]SemanticEntry

// BuildSemanticReport builds semantic entries from contexts and printed facts.
func BuildSemanticReport(printedEnabled bool, records []SemanticRecord, facts []PrintedFact) SemanticReportResult {
	found := SemanticReportResult{}
	numbers := ObservedFactsTyped(printedEnabled, facts, "heading_number")
	theoremHeads := ObservedFactsTyped(printedEnabled, facts, "theorem_head")
	for _, record := range records {
		kind, known := semanticKinds[record.Code]
		if !known {
			continue
		}
		key := strconv.FormatInt(record.Entity, 10)
		if _, seen := found[key]; seen {
			continue
		}
		entry := SemanticEntry{Kind: kind, Entity: record.Entity, Fields: record.Fields.cloneForKind(kind)}
		if printed, observed := numbers[key]; observed && kind == "heading" {
			var counter string
			if entry.Fields.Counter != nil {
				counter = *entry.Fields.Counter
			}
			entry.PrintedNumber = headingNumberOf(counter, printed.Text)
			entry.HasPrintedNumber = true
		}
		if printed, observed := theoremHeads[key]; observed && kind == "theorem" {
			entry.PrintedHead = printed.Text
			entry.HasPrintedHead = true
		}
		found[key] = entry
	}
	addCaptionHeadsTyped(found, printedEnabled, facts)
	addProofHeadsTyped(found, printedEnabled, facts)
	return found
}

// addProofHeadsTyped: a proof's printed head (the \item label amsthm's \proof sets: \proofname or the optional
// argument, with its punctuation) as a proof's semantics; a proof has no context record of its own here.
func addProofHeadsTyped(found SemanticReportResult, printedEnabled bool, facts []PrintedFact) {
	heads := ObservedFactsTyped(printedEnabled, facts, "proof_head")
	for _, fact := range facts {
		if fact.Role != "proof_head" || !fact.HasInt {
			continue
		}
		key := strconv.FormatInt(fact.EntityInt, 10)
		printed, observed := heads[key]
		if _, seen := found[key]; !observed || seen {
			continue
		}
		found[key] = SemanticEntry{Kind: "proof", Entity: fact.EntityInt, PrintedHead: printed.Text, HasPrintedHead: true}
	}
}

func headingNumberOf(counter, text string) string {
	if counter == "chapter" || counter == "part" {
		if number := paperdoc.ChapterNumber(text); number != "" {
			return HeadingNumberText(number)
		}
	}
	return HeadingNumberText(text)
}

func addCaptionHeadsTyped(found SemanticReportResult, printedEnabled bool, facts []PrintedFact) {
	heads := ObservedFactsTyped(printedEnabled, facts, "caption_head")
	for _, fact := range facts {
		if fact.Role != "caption_head" || !fact.HasInt {
			continue
		}
		key := strconv.FormatInt(fact.EntityInt, 10)
		printed, observed := heads[key]
		if !observed {
			continue
		}
		if _, seen := found[key]; seen || fact.Printed.Unobserved == "unnumbered" {
			continue
		}
		found[key] = SemanticEntry{
			Kind:           "caption",
			Entity:         fact.EntityInt,
			PrintedHead:    printed.Text,
			HasPrintedHead: true,
		}
	}
}

// HeadingNumberText is a printed heading number without its spaces around, its ornament and its trailing period.
func HeadingNumberText(text string) string {
	return strings.TrimSuffix(strings.TrimSpace(paperdoc.NumberAlone(text)), ".")
}
