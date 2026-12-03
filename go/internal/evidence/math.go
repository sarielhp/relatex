package evidence

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/omap"
)

const mathMLNamespace = "http://www.w3.org/1998/Math/MathML"

// MathCandidate is a typed math_candidate record.
type MathCandidate struct {
	Formula         int64
	Seq             int64
	Entity          int64
	HasTrial        bool
	Trial           bool
	HasTrialProv    bool
	TrialProvenance string
}

// MathFragment is a typed math_fragment record.
type MathFragment struct {
	Fragment int64
	Formula  int64
	Seq      int64
	Nodes    int64
	Trial    bool
}

// MathRecord is a typed math record.
type MathRecord struct {
	Formula int64
	MathML  string
}

// MathOccurrenceRec is a typed math_occurrence record.
type MathOccurrenceRec struct {
	Fragment int64
	Formula  int64
	First    int64
	Last     int64
	Seq      int64
	Page     int64
}

// MathChoiceDiscard is a typed math_choice_discard diagnostic.
type MathChoiceDiscard struct {
	Seq                int64
	Formula            int64
	HasFormula         bool
	Source             string
	ChosenStyle        int64
	HasStyle           bool
	Choice             int64
	HasChoice          bool
	DiscardedFragments []int64
	DiscardedValid     bool
	KeptFragments      []int64
	KeptValid          bool
	wire               choiceJSON
}

// MathComposition is a typed external_math_composition diagnostic.
type MathComposition struct {
	Seq           int64
	Formula       int64
	HasFormula    bool
	Source        string
	Children      []int64
	ChildrenValid bool
}

// MathInvisible is a typed external_math_without_ink diagnostic.
type MathInvisible struct {
	Seq        int64
	Formula    int64
	Source     string
	ValidKeys  bool
	ValidZeros bool
}

// EquationContext is a typed equation_context record.
type EquationContext struct {
	Entity int64
	Seq    int64
}

// MathStreamInput holds all typed records required to verify math retention.
type MathStreamInput struct {
	Retained     bool
	Adapter      string
	Candidates   []MathCandidate
	Fragments    []MathFragment
	Maths        []MathRecord
	Occurrences  []MathOccurrenceRec
	Choices      []MathChoiceDiscard
	Compositions []MathComposition
	Invisibles   []MathInvisible
	Equations    []EquationContext
}

// MathOccurrenceResult is one completed formula occurrence in a MathReportResult.
type MathOccurrenceResult struct {
	ID        string
	Formula   int64
	Fragments []int64
	Pages     []int64
}

// MathDiagnostic is one diagnostic emitted by math verification.
type MathDiagnostic struct {
	Code         string
	Formulas     []int64
	Formula      int64
	HasFormula   bool
	MissingNodes map[string]int64
}

// MathReportResult is the typed output of BuildMathReport.
type MathReportResult struct {
	Status              string
	Occurrences         []MathOccurrenceResult
	DiscardedCandidates []int64
	TrialFragments      []int64
	Diagnostics         []MathDiagnostic
	ChoiceDiscards      []MathChoiceDiscard
}

type mathEvidence struct {
	in            MathStreamInput
	candidates    *omap.Map[int64, MathCandidate]
	fragments     *omap.Map[int64, MathFragment]
	math          *omap.Map[int64, MathRecord]
	diagnostics   []MathDiagnostic
	open          *omap.Map[int64, *mathOccurrence]
	completed     []*mathOccurrence
	started       int
	choiceDiscard []MathChoiceDiscard
	choiceTrials  map[int64]bool
}

type mathOccurrence struct {
	formula int64
	seen    *omap.Map[int64, *fragmentSeen]
	pages   []int64
	start   int
}

type fragmentSeen struct {
	count int64
	last  int64
}

// BuildMathReport reconciles execution identities and full fragment coverage on typed inputs.
func BuildMathReport(in MathStreamInput) (MathReportResult, error) {
	if !in.Retained {
		return MathReportResult{
			Status:              "unavailable",
			Occurrences:         []MathOccurrenceResult{},
			DiscardedCandidates: []int64{},
			TrialFragments:      []int64{},
			Diagnostics:         []MathDiagnostic{},
		}, nil
	}
	m := &mathEvidence{
		in:           in,
		candidates:   omap.New[int64, MathCandidate](),
		fragments:    omap.New[int64, MathFragment](),
		math:         omap.New[int64, MathRecord](),
		open:         omap.New[int64, *mathOccurrence](),
		choiceTrials: map[int64]bool{},
		diagnostics:  []MathDiagnostic{},
	}
	return m.report()
}

func (m *mathEvidence) report() (MathReportResult, error) {
	if err := m.inventory(); err != nil {
		return MathReportResult{}, err
	}
	if err := m.inventoryCompositions(); err != nil {
		return MathReportResult{}, err
	}
	if err := m.inventoryChoices(); err != nil {
		return MathReportResult{}, err
	}
	for _, record := range m.in.Occurrences {
		if err := m.observe(record); err != nil {
			return MathReportResult{}, err
		}
	}
	for m.open.Len() > 0 {
		_, entry, _ := m.open.First()
		m.incomplete(entry)
	}
	occurrences, retained := m.occurrences()
	if err := m.missingDiagnostics(); err != nil {
		return MathReportResult{}, err
	}
	status := "verified"
	for _, diag := range m.diagnostics {
		if diag.Code != "math_without_visible_nodes" {
			status = "unresolved"
		}
	}
	return MathReportResult{
		Status:              status,
		Occurrences:         occurrences,
		DiscardedCandidates: subtract(m.candidates.Keys(), retained),
		TrialFragments:      m.trialFragments(),
		Diagnostics:         m.diagnostics,
		ChoiceDiscards:      m.choiceDiscard,
	}, nil
}

func (m *mathEvidence) occurrences() ([]MathOccurrenceResult, []int64) {
	sort.SliceStable(m.completed, func(i, j int) bool { return m.completed[i].start < m.completed[j].start })
	occurrences := make([]MathOccurrenceResult, 0, len(m.completed))
	retained := []int64{}
	for index, entry := range m.completed {
		occurrences = append(occurrences, MathOccurrenceResult{
			ID:        "m" + strconv.Itoa(index+1),
			Formula:   entry.formula,
			Fragments: entry.seen.Keys(),
			Pages:     uniquePages(entry.pages),
		})
		if !slices.Contains(retained, entry.formula) {
			retained = append(retained, entry.formula)
		}
	}
	return occurrences, retained
}

func (m *mathEvidence) missingDiagnostics() error {
	missing := []int64{}
	for _, id := range m.candidates.Keys() {
		if !m.math.Has(id) {
			missing = append(missing, id)
		}
	}
	if len(missing) > 0 {
		m.diagnostics = append(m.diagnostics, MathDiagnostic{Code: "missing_mathml", Formulas: missing})
	}
	visible := []int64{}
	m.fragments.Each(func(_ int64, fragment MathFragment) {
		if !m.trial(fragment) {
			visible = append(visible, fragment.Formula)
		}
	})
	trials, err := m.externalTrials()
	if err != nil {
		return err
	}
	invisible, err := m.nativeInvisible()
	if err != nil {
		return err
	}
	empty := subtract(subtract(subtract(m.candidates.Keys(), visible), trials), invisible)
	if len(empty) > 0 {
		m.diagnostics = append(m.diagnostics, MathDiagnostic{Code: "math_without_visible_nodes", Formulas: empty})
	}
	return nil
}

func (m *mathEvidence) trialFragments() []int64 {
	trials := []int64{}
	m.fragments.Each(func(id int64, fragment MathFragment) {
		if m.trial(fragment) {
			trials = append(trials, id)
		}
	})
	return trials
}

func (m *mathEvidence) nativeInvisible() ([]int64, error) {
	result := []int64{}
	for _, record := range m.in.Invisibles {
		candidate, known := m.candidates.Get(record.Formula)
		valid := m.in.Adapter == "external" && record.Source == "native-math-boxes" &&
			record.ValidKeys && record.ValidZeros && known && m.math.Has(record.Formula) &&
			candidate.Seq < record.Seq && !m.hasFragmentOf(record.Formula)
		if !valid {
			return nil, failError("Invalid native invisible-math provenance")
		}
		result = append(result, record.Formula)
	}
	return result, nil
}

func (m *mathEvidence) hasFragmentOf(formula int64) bool {
	found := false
	m.fragments.Each(func(_ int64, fragment MathFragment) {
		if fragment.Formula == formula {
			found = true
		}
	})
	return found
}

func (m *mathEvidence) inventory() error {
	for _, cand := range m.in.Candidates {
		if err := m.validateExternalTrial(cand); err != nil {
			return err
		}
		if m.candidates.Has(cand.Formula) {
			return failError("Duplicate math identity")
		}
		m.candidates.Set(cand.Formula, cand)
	}
	for _, frag := range m.in.Fragments {
		if !m.candidates.Has(frag.Formula) {
			return failError("Unknown formula in fragment")
		}
		if m.fragments.Has(frag.Fragment) {
			return failError("Duplicate math identity")
		}
		m.fragments.Set(frag.Fragment, frag)
	}
	for _, rec := range m.in.Maths {
		if !m.candidates.Has(rec.Formula) {
			return failError("MathML has no execution candidate")
		}
		if err := validateMathML(rec.MathML); err != nil {
			return err
		}
		if m.math.Has(rec.Formula) {
			return failError("Duplicate math identity")
		}
		m.math.Set(rec.Formula, rec)
	}
	return nil
}

func (m *mathEvidence) validateExternalTrial(cand MathCandidate) error {
	if !cand.HasTrial && !cand.HasTrialProv {
		return nil
	}
	if m.in.Adapter == "external" && cand.Trial && cand.TrialProvenance == "amsmath-ifmeasuring" {
		return nil
	}
	return failError("Invalid external math trial provenance")
}

func (m *mathEvidence) externalTrials() ([]int64, error) {
	result := []int64{}
	var trialErr error
	m.candidates.Each(func(id int64, candidate MathCandidate) {
		if trialErr != nil || !candidate.Trial {
			return
		}
		fragments := []MathFragment{}
		m.fragments.Each(func(_ int64, fragment MathFragment) {
			if fragment.Formula == id {
				fragments = append(fragments, fragment)
			}
		})
		if len(fragments) == 0 {
			return
		}
		for _, fragment := range fragments {
			if !fragment.Trial {
				trialErr = failError("Declared external math trial has nontrial fragments")
				return
			}
		}
		result = append(result, id)
	})
	return result, trialErr
}

func validateMathML(text string) error {
	if strings.Contains(text, "<!") {
		return failError("MathML declarations are unsupported")
	}
	decoder := xml.NewDecoder(strings.NewReader(text))
	var root *xml.StartElement
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return failErrorf("Invalid MathML: %s", err.Error())
		}
		if start, ok := token.(xml.StartElement); ok && root == nil {
			element := start
			root = &element
		}
	}
	if root == nil || root.Name.Local != "math" || root.Name.Space != mathMLNamespace {
		return failError("Expected MathML root and namespace")
	}
	return nil
}

func (m *mathEvidence) inventoryChoices() error {
	choices := map[int64]bool{}
	for _, record := range m.in.Choices {
		formula, known := m.candidates.Get(record.Formula)
		valid := record.HasFormula && record.Source == "luatex-mlist-style" &&
			record.HasStyle && record.ChosenStyle >= 0 && record.ChosenStyle <= 7 &&
			record.HasChoice && record.Choice > 0 && !choices[record.Choice] &&
			known && formula.Seq < record.Seq
		if !valid {
			return failError("Invalid math-choice provenance")
		}
		discarded, err := m.choiceFragments(record, record.DiscardedFragments, record.DiscardedValid)
		if err != nil {
			return err
		}
		kept, err := m.choiceFragments(record, record.KeptFragments, record.KeptValid)
		if err != nil {
			return err
		}
		if len(discarded) == 0 || intersects(discarded, kept) {
			return failError("Empty or overlapping math-choice discard")
		}
		for _, id := range discarded {
			m.choiceTrials[id] = true
		}
		m.choiceDiscard = append(m.choiceDiscard, record)
		choices[record.Choice] = true
	}
	return nil
}

func (m *mathEvidence) inventoryCompositions() error {
	for _, record := range m.in.Compositions {
		parent, known := m.candidates.Get(record.Formula)
		valid := m.in.Adapter == "external" && record.Source == "native-alignment-cells" &&
			record.HasFormula && known && parent.Seq < record.Seq &&
			record.ChildrenValid && len(record.Children) > 0 && uniqueInt64s(record.Children)
		if !valid {
			return failError("Invalid native math composition")
		}
		for _, child := range record.Children {
			if err := m.validateChild(child, parent); err != nil {
				return err
			}
		}
	}
	return nil
}

func (m *mathEvidence) validateChild(id int64, parent MathCandidate) error {
	candidate, known := m.candidates.Get(id)
	if !known || id >= parent.Formula || candidate.Seq >= parent.Seq || !m.adoptable(candidate, parent) {
		return failError("Foreign or premature native matrix cell")
	}
	return nil
}

func (m *mathEvidence) adoptable(candidate, parent MathCandidate) bool {
	if candidate.Entity == parent.Entity {
		return true
	}
	for _, eq := range m.in.Equations {
		if eq.Entity == candidate.Entity && eq.Seq < candidate.Seq {
			return true
		}
	}
	return false
}

func (m *mathEvidence) choiceFragments(record MathChoiceDiscard, list []int64, validList bool) ([]int64, error) {
	if !validList || !uniqueInt64s(list) {
		return nil, failError("Invalid math-choice fragment list")
	}
	for _, id := range list {
		fragment, known := m.fragments.Get(id)
		if id <= 0 || !known || fragment.Formula != record.Formula || fragment.Seq >= record.Seq {
			return nil, failError("Dangling, foreign, or premature math-choice fragment")
		}
	}
	return list, nil
}

func (m *mathEvidence) trial(fragment MathFragment) bool {
	return fragment.Trial || m.choiceTrials[fragment.Fragment]
}

func (m *mathEvidence) observe(record MathOccurrenceRec) error {
	fragment, known := m.fragments.Get(record.Fragment)
	if !known || fragment.Formula != record.Formula {
		return failError("Dangling math fragment")
	}
	if m.trial(fragment) {
		return failError("Trial mathematics survived shipout")
	}
	if err := validateRange(record, fragment); err != nil {
		return err
	}
	entry, open := m.open.Get(record.Formula)
	if !open {
		entry = m.startOccurrence(record.Formula)
		m.open.Set(record.Formula, entry)
	}
	seen, err := seenFragment(entry, record.Fragment)
	if err != nil {
		return err
	}
	if seen.last >= record.First {
		if record.First != 1 {
			return failError("Overlapping or reversed math ranges before a complete occurrence")
		}
		m.incomplete(entry)
		entry = m.startOccurrence(record.Formula)
		m.open.Set(record.Formula, entry)
		seen, err = seenFragment(entry, record.Fragment)
		if err != nil {
			return err
		}
	}
	seen.count += record.Last - record.First + 1
	seen.last = record.Last
	entry.pages = append(entry.pages, record.Page)
	if m.covered(entry) {
		m.completed = append(m.completed, entry)
		m.open.Delete(entry.formula)
	}
	return nil
}

func seenFragment(entry *mathOccurrence, id int64) (*fragmentSeen, error) {
	seen, ok := entry.seen.Get(id)
	if !ok {
		return nil, fmt.Errorf("key not found: %d", id)
	}
	return seen, nil
}

func (m *mathEvidence) covered(entry *mathOccurrence) bool {
	complete := true
	entry.seen.Each(func(id int64, found *fragmentSeen) {
		fragment, _ := m.fragments.Get(id)
		if found.count != fragment.Nodes {
			complete = false
		}
	})
	return complete
}

func (m *mathEvidence) startOccurrence(formula int64) *mathOccurrence {
	m.started++
	entry := &mathOccurrence{formula: formula, seen: omap.New[int64, *fragmentSeen](), pages: []int64{}, start: m.started}
	m.fragments.Each(func(id int64, fragment MathFragment) {
		if fragment.Formula == formula && !m.trial(fragment) {
			entry.seen.Set(id, &fragmentSeen{})
		}
	})
	return entry
}

func validateRange(record MathOccurrenceRec, fragment MathFragment) error {
	if record.First <= 0 || record.First > record.Last || record.Last > fragment.Nodes {
		return failError("Invalid retained math range")
	}
	if record.Seq <= fragment.Seq {
		return failError("Math occurrence precedes fragment definition")
	}
	return nil
}

func (m *mathEvidence) incomplete(entry *mathOccurrence) {
	missing := map[string]int64{}
	entry.seen.Each(func(id int64, seen *fragmentSeen) {
		fragment, _ := m.fragments.Get(id)
		missing[strconv.FormatInt(id, 10)] = fragment.Nodes - seen.count
	})
	m.diagnostics = append(m.diagnostics, MathDiagnostic{
		Code:         "incomplete_math_occurrence",
		Formula:      entry.formula,
		HasFormula:   true,
		MissingNodes: missing,
	})
	m.open.Delete(entry.formula)
}
