package evidence

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/stream"
)

var citationFields = map[string][]string{
	"citation_call": {"citation", "requested"}, "citation_sorted": {"citation", "keys"},
	"citation_link": {"citation", "citation_link", "key", "number"}, "citation_link_end": {"citation_link"},
	"citation_end": {"citation"}, "bibliography_begin": {"bibliography"},
	"bibliography_entry": {"entry", "bibliography", "key"}, "bibliography_anchor": {"entry", "key", "number"},
	"bibliography_entry_end": {"entry"}, "bibliography_end": {"bibliography"},
	"citation_retained":     {"citation", "owner", "first", "last", "page"},
	"bibliography_retained": {"entry", "owner", "first", "last", "page"},
}

// ErrEmptyStream indicates that an evidence adapter received no collector records.
var ErrEmptyStream = errors.New("empty collector stream")

// ObservedPrinted is the printed value of a record that carries one.
func ObservedPrinted(record map[string]any) (Printed, bool) {
	return ParsePrinted(decodeRawPrinted(record))
}

// PrintedNumber is the number a label prints, when the collector observed it.
func PrintedNumber(record map[string]any) (Printed, bool) {
	return ParsePrintedNumber(decodeRawPrinted(record))
}

// ReadPrintedFacts decodes the printed facts of a stream with the printed extension.
func ReadPrintedFacts(records []map[string]any) ([]PrintedFact, error) {
	if len(records) == 0 || !stream.Enabled(records[0], "printed-0.1") {
		return nil, nil
	}
	return decodePrintedFacts(records)
}

// MathReport reads collector JSON and verifies math retention.
func MathReport(records []map[string]any) (MathReportResult, error) {
	if len(records) == 0 {
		return MathReportResult{}, ErrEmptyStream
	}
	in, err := decodeMathInput(records)
	if err != nil {
		return MathReportResult{}, err
	}
	res, err := BuildMathReport(in)
	if err != nil {
		return MathReportResult{}, refusal("%s", err)
	}
	return res, nil
}

// CitationReport reads collector JSON and verifies citation retention.
func CitationReport(records []map[string]any) (CitationReportResult, error) {
	if len(records) == 0 {
		return CitationReportResult{}, ErrEmptyStream
	}
	in, err := decodeCitationInput(records)
	if err != nil {
		var failure stagefail.Failure
		if errors.As(err, &failure) && failure.Lookup {
			return CitationReportResult{}, refusal("Invalid citation evidence: %s", err)
		}
		return CitationReportResult{}, err
	}
	res, buildErr := BuildCitationReport(in)
	if buildErr == nil {
		return res, nil
	}
	if lookup, ok := errors.AsType[LookupError](buildErr); ok {
		return CitationReportResult{}, refusal("Invalid citation evidence: %s", lookup)
	}
	return CitationReportResult{}, refusal("%s", buildErr)
}

func decodeRawPrinted(record map[string]any) RawPrinted {
	val, present := record["printed"]
	if !present {
		return RawPrinted{}
	}
	printed, isObj := val.(map[string]any)
	if !isObj {
		return RawPrinted{Present: true, IsObject: false}
	}
	text, hasText := printed["text"].(string)
	scripts, _ := printed["scripts"].(string)
	unobs, _ := printed["unobserved"].(string)
	return RawPrinted{Present: true, IsObject: true, HasText: hasText, Text: text, Scripts: scripts, Unobserved: unobs}
}

func decodePrintedFacts(records []map[string]any) ([]PrintedFact, error) {
	facts := []PrintedFact{}
	for _, record := range records {
		if record["kind"] != "diagnostic" || record["code"] != "printed_fact" {
			continue
		}
		role, _ := record["role"].(string)
		var read recordReader
		entityVal := read.field(record, "entity")
		entity := read.jsonText(entityVal)
		if read.err != nil {
			return nil, read.err
		}
		entityInt, hasInt := entityVal.(int64)
		facts = append(facts, PrintedFact{
			Entity:    entity,
			EntityInt: entityInt,
			HasInt:    hasInt,
			Role:      role,
			Printed:   decodeRawPrinted(record),
		})
	}
	return facts, nil
}

func decodeMathInput(records []map[string]any) (MathStreamInput, error) {
	if !stream.Retained(records[0]) {
		return MathStreamInput{}, nil
	}
	adapter, _ := records[0]["adapter"].(string)
	in := MathStreamInput{Retained: true, Adapter: adapter}
	for _, record := range records {
		var read recordReader
		switch read.field(record, "kind") {
		case "math_candidate":
			in.Candidates = append(in.Candidates, decodeMathCandidate(&read, record))
		case "math_fragment":
			in.Fragments = append(in.Fragments, decodeMathFragment(&read, record))
		case "math":
			in.Maths = append(in.Maths, MathRecord{Formula: readInt(&read, record, "formula"), MathML: readText(&read, record, "mathml")})
		case "math_occurrence":
			in.Occurrences = append(in.Occurrences, decodeMathOccurrence(&read, record))
		case "equation":
			if record["type"] == "context" {
				entity, _ := read.field(record, "entity").(int64)
				seq, _ := record["seq"].(int64)
				in.Equations = append(in.Equations, EquationContext{Entity: entity, Seq: seq})
			}
		case "formula":
			decodeFormulaRecord(&read, &in, record)
		case "diagnostic":
			decodeMathDiagnostic(&read, &in, record)
		}
		if read.err != nil {
			return MathStreamInput{}, read.err
		}
	}
	return in, nil
}

func decodeMathCandidate(read *recordReader, record map[string]any) MathCandidate {
	_, hasTrial := record["trial"]
	trialVal, _ := record["trial"].(bool)
	prov, _ := record["trial_provenance"].(string)
	_, hasProvKey := record["trial_provenance"]
	entity, _ := record["entity"].(int64)
	seq, _ := record["seq"].(int64)
	return MathCandidate{
		Formula:         readInt(read, record, "formula"),
		Seq:             seq,
		Entity:          entity,
		HasTrial:        hasTrial,
		Trial:           trialVal,
		HasTrialProv:    hasProvKey,
		TrialProvenance: prov,
	}
}

func decodeMathFragment(read *recordReader, record map[string]any) MathFragment {
	trialVal := read.field(record, "trial")
	seq, _ := record["seq"].(int64)
	nodes, _ := record["nodes"].(int64)
	return MathFragment{
		Fragment: readInt(read, record, "fragment"),
		Formula:  readInt(read, record, "formula"),
		Seq:      seq,
		Nodes:    nodes,
		Trial:    trialVal != nil && trialVal != false,
	}
}

func decodeMathOccurrence(read *recordReader, record map[string]any) MathOccurrenceRec {
	page, _ := read.field(record, "page").(int64)
	return MathOccurrenceRec{
		Fragment: readInt(read, record, "fragment"),
		Formula:  readInt(read, record, "formula"),
		First:    readInt(read, record, "first"),
		Last:     readInt(read, record, "last"),
		Seq:      readInt(read, record, "seq"),
		Page:     page,
	}
}

func decodeFormulaRecord(read *recordReader, in *MathStreamInput, record map[string]any) {
	switch read.jsonText(record["type"]) {
	case "composition":
		formula, hasFormula := record["formula"].(int64)
		src, _ := record["source"].(string)
		seq, _ := record["seq"].(int64)
		children, valid := decodeIntList(record["children"])
		in.Compositions = append(in.Compositions, MathComposition{
			Seq: seq, Formula: formula, HasFormula: hasFormula,
			Source: src, Children: children, ChildrenValid: valid,
		})
	case "choice_discard":
		formula, hasFormula := record["formula"].(int64)
		src, _ := record["source"].(string)
		seq, _ := record["seq"].(int64)
		style, hasStyle := record["chosen_style"].(int64)
		choice, hasChoice := record["choice"].(int64)
		disc, discOK := decodeIntList(record["discarded_fragments"])
		kept, keptOK := decodeIntList(record["kept_fragments"])
		in.Choices = append(in.Choices, MathChoiceDiscard{
			Seq: seq, Formula: formula, HasFormula: hasFormula, Source: src,
			ChosenStyle: style, HasStyle: hasStyle, Choice: choice, HasChoice: hasChoice,
			DiscardedFragments: disc, DiscardedValid: discOK,
			KeptFragments: kept, KeptValid: keptOK, wire: decodeChoiceJSON(record),
		})
	}
}

func decodeMathDiagnostic(read *recordReader, in *MathStreamInput, record map[string]any) {
	if read.jsonText(record["type"]) == "" && record["code"] == "external_math_without_ink" {
		src, _ := record["source"].(string)
		keys := sortedMapKeys(record)
		validKeys := slices.Equal(keys, []string{"code", "formula", "glyphs", "kind", "rules", "seq", "source"})
		validZeros := canonjson.Equal(record["glyphs"], int64(0)) && canonjson.Equal(record["rules"], int64(0))
		in.Invisibles = append(in.Invisibles, MathInvisible{
			Seq: readInt(read, record, "seq"), Formula: readInt(read, record, "formula"),
			Source: src, ValidKeys: validKeys, ValidZeros: validZeros,
		})
	}
}

func decodeIntList(value any) ([]int64, bool) {
	list, ok := value.([]any)
	if !ok {
		return nil, false
	}
	out := make([]int64, 0, len(list))
	for _, item := range list {
		id, isInt := item.(int64)
		if !isInt {
			return nil, false
		}
		out = append(out, id)
	}
	return out, true
}

func decodeCitationInput(records []map[string]any) (CitationStreamInput, error) {
	in := CitationStreamInput{CitationsEnabled: stream.Enabled(records[0], "citations-0.1")}
	for _, row := range records {
		var read recordReader
		src, _ := row["source"].(string)
		if slices.Contains(citationSources, src) {
			in.Events = append(in.Events, decodeCitationEvent(&read, row))
		}
		switch read.field(row, "kind") {
		case "flow_candidate":
			in.Owners = append(in.Owners, decodeFlowOwner(&read, row))
		case "flow_occurrence":
			page, _ := read.field(row, "page").(int64)
			in.Occurrences = append(in.Occurrences, FlowOccurrence{
				Owner: readInt(&read, row, "owner"),
				First: readInt(&read, row, "first"),
				Last:  readInt(&read, row, "last"),
				Page:  page,
			})
		}
		if read.err != nil {
			return CitationStreamInput{}, read.err
		}
	}
	return in, nil
}

func decodeCitationEvent(read *recordReader, row map[string]any) CitationEvent {
	code := readText(read, row, "code")
	kind, _ := row["kind"].(string)
	src, _ := row["source"].(string)
	ev := CitationEvent{
		Code:            code,
		Kind:            kind,
		Source:          src,
		Printed:         decodeRawPrinted(row),
		ValidationError: validateCitationMap(row, code),
	}
	ev.Seq, _ = citationInt(row["seq"])
	ev.Citation, _ = citationInt(row["citation"])
	ev.CitationLink, ev.HasCitationLink = citationInt(row["citation_link"])
	ev.Bibliography, _ = citationInt(row["bibliography"])
	ev.Section, _ = citationInt(row["section"])
	ev.Entry, _ = citationInt(row["entry"])
	ev.Owner, _ = citationInt(row["owner"])
	ev.First, _ = citationInt(row["first"])
	ev.Last, _ = citationInt(row["last"])
	ev.Page, _ = citationInt(row["page"])
	ev.Key, _ = row["key"].(string)
	ev.Keys, _ = row["keys"].(string)
	ev.Requested, _ = row["requested"].(string)
	ev.Number, _ = row["number"].(string)
	return ev
}

// citationOptional are the fields that a record has only in some documents: the link, and biblatex's reference section.
var citationOptional = map[string]string{
	"citation_retained": "citation_link", "citation_call": "section", "bibliography_begin": "section",
}

func validateCitationMap(row map[string]any, code string) string {
	fields, known := citationFields[code]
	if !known {
		return "Unknown citation event"
	}
	if row["kind"] != "diagnostic" || !positiveJSONInt(row["seq"]) {
		return "Invalid citation observation record"
	}
	optional := []string{}
	checked := row
	if printed, has := row["printed"]; has {
		if _, isObj := printed.(map[string]any); !isObj {
			return "Invalid citation event field type"
		}
		checked = withoutMapKey(row, "printed")
	}
	if field, may := citationOptional[code]; may && checked[field] != nil {
		optional = []string{field}
	}
	expected := append(append([]string{"seq", "kind", "code", "source"}, fields...), optional...)
	sort.Strings(expected)
	if !slices.Equal(sortedMapKeys(checked), expected) {
		return "Unknown or missing citation event fields"
	}
	for _, field := range append(append([]string{}, fields...), optional...) {
		value := checked[field]
		var valid bool
		if field == "key" || field == "keys" || field == "requested" || field == "number" {
			_, valid = value.(string)
		} else {
			valid = positiveJSONInt(value)
		}
		if !valid {
			return "Invalid citation event field type"
		}
	}
	return ""
}

func positiveJSONInt(value any) bool {
	return value != canonjson.Integer("") && canonjson.PositiveInt(value)
}

func citationInt(value any) (int64, bool) {
	switch n := value.(type) {
	case int64:
		return n, true
	case canonjson.Integer:
		parsed, err := strconv.ParseInt(string(n), 10, 64)
		return parsed, err == nil
	default:
		return 0, false
	}
}

func decodeFlowOwner(read *recordReader, row map[string]any) FlowOwner {
	rawItems := readValue[[]any](read, read.field(row, "items"), "an array")
	items := make([]FlowItem, len(rawItems))
	for index, value := range rawItems {
		item := readValue[map[string]any](read, value, "an object")
		if read.err != nil {
			return FlowOwner{}
		}
		fi := FlowItem{}
		if v := item["citation"]; v != nil && v != false {
			fi.HasCitation = true
			fi.Citation, _ = v.(int64)
		}
		if v := item["citation_link"]; v != nil && v != false {
			fi.HasCitationLink = true
			fi.CitationLink, _ = v.(int64)
		}
		if v := item["bibliography_entry"]; v != nil && v != false {
			fi.HasBibliographyEntry = true
			fi.BibliographyEntry, _ = v.(int64)
		}
		items[index] = fi
	}
	seq, _ := row["seq"].(int64)
	return FlowOwner{Owner: readInt(read, row, "owner"), Seq: seq, Items: items}
}

func sortedMapKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func withoutMapKey(row map[string]any, key string) map[string]any {
	copied := map[string]any{}
	for name, value := range row {
		if name != key {
			copied[name] = value
		}
	}
	return copied
}

func refusal(format string, args ...any) stagefail.Failure {
	return stagefail.Failure{Message: fmt.Sprintf(format, args...)}
}

// recordReader keeps the first refusal in the order the fields are read.
type recordReader struct{ err error }

func (r *recordReader) field(m map[string]any, key string) any {
	if r.err != nil {
		return nil
	}
	v, ok := m[key]
	if !ok {
		r.err = stagefail.Failure{Message: fmt.Sprintf("key not found: %q", key), Lookup: true}
	}
	return v
}

func readValue[T any](r *recordReader, value any, label string) T {
	result, ok := value.(T)
	if !ok && r.err == nil {
		r.err = refusal("expected %s, got %T", label, value)
	}
	return result
}

func readInt(r *recordReader, row map[string]any, key string) int64 {
	return readValue[int64](r, r.field(row, key), "an integer")
}

func readText(r *recordReader, row map[string]any, key string) string {
	return readValue[string](r, r.field(row, key), "a string")
}

func (r *recordReader) jsonText(value any) string {
	if r.err != nil {
		return ""
	}
	switch value.(type) {
	case nil, string, bool, int64, canonjson.Integer:
		return ojson.ToS(value)
	}
	// ToS uses canonical JSON for numbers and for scalars inside arrays and objects.
	if _, err := canonjson.Marshal(value); err != nil {
		r.err = refusal("%s", err)
		return ""
	}
	return ojson.ToS(value)
}
