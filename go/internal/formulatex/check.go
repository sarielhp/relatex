package formulatex

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"time"

	"github.com/sarielhp/relatex/internal/authormath"
	"github.com/sarielhp/relatex/internal/mathml"
	"github.com/sarielhp/relatex/internal/texsandbox"
)

// Summary counts a document's formulas by the round trip's outcome. Failures are by class: the
// construct the serializer does not write, "not typeset", or where the MathML first differs.
type Summary struct {
	Formulas int
	Verified int
	Typeset  int // formulas typeset in this run; the rest came from the cache
	Failures map[string]int
	Seconds  float64

	typeset map[string]string // a failed formula's typeset MathML by its MathML, for reports
}

// result is one formula's outcome, as the cache keeps it.
type result struct {
	Status      string `json:"status"` // "verified" or "failed"
	Text        string `json:"text,omitempty"`
	Environment string `json:"environment,omitempty"`
	Display     bool   `json:"display,omitempty"`
	Class       string `json:"class,omitempty"`
	typeset     string // the MathML the round trip made, kept for reports only
}

// pending is a formula written but not yet proven, with the nodes that share its MathML.
type pending struct {
	key     string
	mathml  string
	formula Formula
}

// Check gives each math node whose TeX round-trips its formula_tex: the TeX written from its
// MathML, typeset again with Preamble alone in one LuaLaTeX run, and compared with the node's
// MathML by decision 064's projection. Formulas known from the cache are not typeset again.
func Check(nodes []map[string]any, root, work, engine, project string) Summary {
	formulas := make([]FormulaCheck, len(nodes))
	for i, node := range nodes {
		if node["type"] == "math" {
			formulas[i].MathML, _ = node["mathml"].(string)
		}
	}
	summary, err := CheckFormulas(formulas, root, work, engine, project)
	if err != nil {
		panic(err)
	}
	for i, formula := range formulas {
		if formula.TeX != nil {
			nodes[i]["formula_tex"] = formula.TeX.Map()
		}
	}
	return summary
}

// FormulaCheck pairs the observed MathML with its verified TeX, when there is one.
type FormulaCheck struct {
	MathML string
	TeX    *VerifiedTeX
}

// VerifiedTeX is the TeX annotation of a formula that round-tripped.
type VerifiedTeX struct {
	Text        string
	Environment string
}

// CheckFormulas verifies each formula's derived TeX and records successful round trips. The
// verdict cache is best-effort: a cache that cannot be loaded is one warning and an empty
// in-memory cache (this run typesets its formulas afresh and keeps none of the verdicts),
// never an error — the conversion still succeeds.
func CheckFormulas(formulas []FormulaCheck, root, work, engine, project string) (_ Summary, err error) {
	defer texsandbox.Recover(&err)
	started := time.Now()
	summary := Summary{Failures: map[string]int{}, typeset: map[string]string{}}
	doctor := texsandbox.Current(engine)
	prefix := keyPrefix(doctor, root)
	cache, cerr := loadOutcomeCache(project, prefix)
	if cerr != nil {
		fmt.Fprintf(os.Stderr, "formula-tex cache left out: %v\n", cerr)
		cache = newOutcomeCache("", prefixDigest(prefix))
	}
	outcomes := map[string]result{}
	candidates := []pending{}
	for _, formula := range formulas {
		mathml := formula.MathML
		if mathml == "" {
			continue
		}
		key := mathmlDigest(mathml)
		if _, seen := outcomes[key]; seen {
			continue
		}
		if cached, found := cache.lookup(key); found {
			outcomes[key] = cached
			continue
		}
		formula, writeErr := Write(mathml)
		if writeErr != nil {
			outcomes[key] = result{Status: "failed", Class: writeErr.Error()}
			cache.store(key, outcomes[key])
			continue
		}
		outcomes[key] = result{Status: "pending"}
		candidates = append(candidates, pending{key: key, mathml: mathml, formula: formula})
	}
	trip, err := roundTrip(candidates, root, work, doctor)
	if err != nil {
		return Summary{}, err
	}
	// A run that typeset none of its formulas failed as a whole (luaotfload without a writable cache,
	// a crash): its outcomes say nothing about the formulas, so the next run tries them again.
	kept := !typesetNothing(trip)
	for key, outcome := range trip {
		outcomes[key] = outcome
		if kept {
			cache.store(key, outcome)
		}
	}
	summary.Typeset = len(candidates)
	for i := range formulas {
		mathml := formulas[i].MathML
		if mathml == "" {
			continue
		}
		summary.Formulas++
		outcome := outcomes[mathmlDigest(mathml)]
		if outcome.Status != "verified" {
			summary.Failures[outcome.Class]++
			if outcome.typeset != "" {
				summary.typeset[mathml] = outcome.typeset
			}
			continue
		}
		summary.Verified++
		formulas[i].TeX = &VerifiedTeX{Text: outcome.Text, Environment: outcome.Environment}
	}
	summary.Seconds = time.Since(started).Seconds()
	return summary, nil
}

// Map encodes the verified formula TeX annotation.
func (tex *VerifiedTeX) Map() map[string]any {
	field := map[string]any{"text": tex.Text}
	if tex.Environment != "" {
		field["environment"] = tex.Environment
	}
	return field
}

// roundTrip typesets the candidates in one run and judges each against its MathML.
func roundTrip(candidates []pending, root, work string, doctor *texsandbox.Doctor) (map[string]result, error) {
	outcomes := map[string]result{}
	if len(candidates) == 0 {
		return outcomes, nil
	}
	if err := os.MkdirAll(work, 0o755); err != nil {
		return nil, err
	}
	ids := make([]string, len(candidates))
	for index, item := range candidates {
		ids[index] = authormath.CandidateID(index)
		if err := os.WriteFile(filepath.Join(work, ids[index]+".tex"), []byte(candidateSource(item.formula)), 0o644); err != nil {
			return nil, err
		}
	}
	typesetter := &authormath.Typesetter{Directory: work, Header: Preamble, Doctor: doctor, ResourceRoot: root, Attempt: "formula-tex"}
	typeset, err := typesetter.Typeset(ids)
	if err != nil {
		return nil, err
	}
	for index, item := range candidates {
		outcomes[item.key] = judge(item, typeset[ids[index]])
	}
	return outcomes, nil
}

// typesetNothing reports whether a round trip with candidates typeset none of them.
func typesetNothing(outcomes map[string]result) bool {
	for _, outcome := range outcomes {
		if outcome.Class != notTypeset {
			return false
		}
	}
	return len(outcomes) > 0
}

// notTypeset is the failure class of a candidate TeX gave no MathML for.
const notTypeset = "not typeset"

// judge compares a candidate's typeset MathML with its own: formulas nested in it (a \text's
// math, a \left's measured delimiter) come before it, so the last one is the candidate's.
func judge(item pending, list []string) result {
	if len(list) == 0 {
		return result{Status: "failed", Class: notTypeset}
	}
	last := list[len(list)-1]
	if difference := authormath.Difference(plainWords(item.mathml), plainWords(last)); difference != "" {
		return result{Status: "failed", Class: differenceClass(difference), typeset: last}
	}
	return result{Status: "verified", Text: item.formula.Text, Environment: item.formula.Environment, Display: item.formula.Display}
}

var textLetters = regexp.MustCompile(`<mtext[^>]*>[^<]+`)

// plainWords is a formula with the words of its texts in plain letters: the collector does not record the font of a text in this
// run, so the style of the words is not compared. It is the command the writer wrote for their class (wordCommands).
func plainWords(source string) string {
	return textLetters.ReplaceAllStringFunc(source, mathml.PlainLetters)
}

var (
	positions = regexp.MustCompile(`\[\d+\]`)
	quoted    = regexp.MustCompile(`"(?:[^"\\]|\\.)*"`)
)

// differenceClass is a difference without its positions and texts: where the trees differ.
func differenceClass(difference string) string {
	return "differs " + quoted.ReplaceAllString(positions.ReplaceAllString(difference, ""), `"…"`)
}

// Classes is the summary's failure classes, the most frequent first.
func (s Summary) Classes() []string {
	classes := make([]string, 0, len(s.Failures))
	for class := range s.Failures {
		classes = append(classes, class)
	}
	sort.Slice(classes, func(i, j int) bool {
		if s.Failures[classes[i]] != s.Failures[classes[j]] {
			return s.Failures[classes[i]] > s.Failures[classes[j]]
		}
		return classes[i] < classes[j]
	})
	return classes
}
