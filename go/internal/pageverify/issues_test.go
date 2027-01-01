package pageverify

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func scriptOf(formula int, sign, text string) Finding {
	return Finding{Page: formula/10 + 1, Formula: formula, ID: fmt.Sprintf("n-%08d", formula), Kind: "script", Text: "«" + sign + "» after «x» is printed " + text,
		Shown: "x_" + sign, TeX: "x_" + sign}
}

func TestTheSameDifferenceIsOneIssue(t *testing.T) {
	found := []Finding{scriptOf(1, "i", "lowered 0.15 em, on the page lowered 0.42 em"), scriptOf(2, "j", "lowered 0.15 em, on the page lowered 0.48 em"),
		scriptOf(12, "i", "lowered 0.15 em, on the page lowered 0.45 em")}
	issues, numbers := Issues(found)
	if len(issues) != 1 || numbers[0] != 1 || numbers[2] != 1 {
		t.Fatalf("issues %+v, numbers %v", issues, numbers)
	}
	one := issues[0]
	if one.Text != "«…» after «x» is printed lowered 0.15 em, on the page lowered 0.42-0.48 em" {
		t.Errorf("text %q", one.Text)
	}
	if one.Harmful || one.Count != 3 || one.Signs[0] != (SignCount{"i", 2}) || one.Signs[1] != (SignCount{"j", 1}) || fmt.Sprint(one.Pages) != "[1 2]" || len(one.IDs) != 3 {
		t.Errorf("issue %+v", one)
	}
}

// What points the other way is another issue, whether words or only the numbers tell it.
func TestOppositeDirectionsAreTwoIssues(t *testing.T) {
	for _, pair := range [][2]Finding{
		{scriptOf(1, "i", "lowered 0.15 em, on the page lowered 0.45 em"), scriptOf(2, "i", "lowered 0.45 em, on the page lowered 0.15 em")},
		{scriptOf(1, "i", "raised 0.36 em, on the page raised 0.7 em"), scriptOf(2, "i", "lowered 0.36 em, on the page lowered 0.7 em")},
		{{Kind: "size", Text: "«b» after «a» is printed in the same size, on the page smaller"}, {Kind: "size", Text: "«b» after «a» is printed smaller, on the page in the same size"}},
		{{Kind: "accent", Text: "«˜» is printed over 3 signs, on the page over 1 sign"}, {Kind: "accent", Text: "«˜» is printed over 1 sign, on the page over 3 signs"}},
	} {
		if issues, _ := Issues(pair[:]); len(issues) != 2 {
			t.Errorf("%q and %q are %d issue", pair[0].Text, pair[1].Text, len(issues))
		}
	}
}

func TestOneSignAndSeveralSignsAreOneIssue(t *testing.T) {
	issues, _ := Issues([]Finding{{Kind: "accent", Text: "«˜» is printed over 3 signs, on the page over 1 sign"}, {Kind: "accent", Text: "«ˆ» is printed over 5 signs, on the page over 2 signs"}})
	if len(issues) != 1 || issues[0].Text != "«…» is printed over 3-5 signs, on the page over 1-2 signs" {
		t.Errorf("issues %+v", issues)
	}
}

// Lost, added and reordered signs are the issue themselves; so is all of a kind nobody has judged yet.
func TestOnlyEqualSignsAreOneIssueWhereTheSignsAreIt(t *testing.T) {
	for _, kind := range []string{"lost", "added", "order", "a kind of tomorrow"} {
		found := []Finding{{Kind: kind, Text: "«a» is it"}, {Kind: kind, Text: "«b» is it"}, {Kind: kind, Text: "«a» is it"}}
		issues, _ := Issues(found)
		if len(issues) != 2 || !issues[0].Harmful || issues[0].Text != "«a» is it" || issues[0].Count != 2 {
			t.Errorf("%s: issues %+v", kind, issues)
		}
	}
}

func TestEquationNumbersAreNoMeasures(t *testing.T) {
	found := []Finding{{Kind: "number", Text: "the number (3) is printed on the line of «a», on the page 1.5 em below it"},
		{Kind: "number", Text: "the number (B.10) is printed on the line of «b», on the page 2 em below it"}}
	issues, _ := Issues(found)
	if len(issues) != 1 || issues[0].Text != "the number (…) is printed on the line of «…», on the page 1.5-2 em below it" || issues[0].Signs[0].Sign != "(3)" {
		t.Errorf("issues %+v", issues)
	}
}

// One lost sign among 600 mild findings is the first thing told in every form.
func plantedReport() []Finding {
	var found []Finding
	for index := range 600 {
		found = append(found, scriptOf(index, string(rune('a'+index%20)), "lowered 0.15 em, on the page lowered 0.45 em"))
	}
	lost := Finding{Page: 7, Formula: 601, ID: "n-00000601", Kind: "lost", Text: "«γ» is printed and not on the page", Shown: "x",
		TeX: strings.Repeat("a+", 80) + `\gamma` + strings.Repeat("+b", 80)}
	return append(found[:300:300], append([]Finding{lost}, found[300:]...)...)
}

func TestAHarmfulFindingIsToldFirst(t *testing.T) {
	found := plantedReport()
	issues, numbers := Issues(found)
	if len(issues) != 2 || issues[0].Kind != "lost" || numbers[300] != 1 || numbers[0] != 2 {
		t.Fatalf("issues %+v", issues)
	}
	text := Summary(found, nil, 700, false)
	if lost, mild := strings.Index(text, "«γ» is printed"), strings.Index(text, "MILD"); lost < 0 || mild < lost {
		t.Errorf("summary %q", text)
	}
	for _, want := range []string{"600 times", "and 12 more (--all or --json lists them)", "601 findings of 2 kinds in 2 issues, 1 harmful"} {
		if !strings.Contains(text, want) {
			t.Errorf("summary lacks %q: %s", want, text)
		}
	}
	if encoded, err := json.Marshal(issues); err != nil || !strings.HasPrefix(string(encoded), `[{"issue":1,"harmful":true,"kind":"lost"`) {
		t.Errorf("json %.200s, %v", encoded, err)
	}
}

func TestTheCompactReport(t *testing.T) {
	found := plantedReport()
	ids := make([]string, len(found))
	for index := range found {
		ids[index] = found[index].ID
	}
	text := Compact(CompactReport{Product: "p", Findings: found, Skipped: []Skipped{{"n-1", noGlyphs}}, Formulas: 700, IDs: ids, Most: 2000})
	lines := strings.Split(strings.TrimSpace(text), "\n")
	if len(lines) != 6 || len(text) > 2000 || !strings.HasPrefix(lines[0], "p: web page against printed PDF, 699 formulas compared, 1 not") {
		t.Fatalf("%d bytes: %s", len(text), text)
	}
	if !strings.HasPrefix(lines[3], "harmful lost 1: «γ»") || !strings.Contains(lines[3], `\gamma+b`) || strings.Contains(lines[3], strings.Repeat("a+", 40)) {
		t.Errorf("line %q", lines[3])
	}
	if !strings.HasPrefix(lines[4], "mild script 600: ") || !strings.Contains(lines[4], "+8 more signs") {
		t.Errorf("line %q", lines[4])
	}
	tight := Compact(CompactReport{Findings: found, Formulas: 700, IDs: ids, Most: 10})
	if !strings.Contains(tight, "harmful lost 1") || strings.Contains(tight, "mild script") || !strings.Contains(tight, "1 mild issue left out: script 600.") {
		t.Errorf("tight %q", tight)
	}
}

func TestShortIDsAreUnique(t *testing.T) {
	short := shortIDs([]string{"n-0123456789", "n-0123456abc", "n-ff"})
	if short("n-0123456789") != "n-01234567" || short("n-0123456abc") != "n-0123456a" || short("n-ff") != "n-ff" || short("other") != "other" {
		t.Errorf("%s %s %s", short("n-0123456789"), short("n-0123456abc"), short("n-ff"))
	}
}

func TestPageRanges(t *testing.T) {
	if text, left := pageRanges([]int{2, 3, 4, 9, 11, 12}, 2, ","); text != "2-4,9" || left != 2 {
		t.Errorf("%q, %d", text, left)
	}
}

// The words part tells what stands around a lost word, and what is printed beside what the page has.
func TestIssuesOfWords(t *testing.T) {
	found := []Finding{
		TextFinding("lost", "«very» is printed (it is _ good (so) and is not on the page", 1),
		TextFinding("lost", "«very» is printed (that _ day) and is not on the page", 4),
		TextFinding("lost", "«not» is printed (it is _ good) and is not on the page", 2),
		TextFinding("spacing", "«II A» is printed, «IIA» is on the page", 1),
		TextFinding("spacing", "«I B» is printed, «IB» is on the page", 2),
		TextFinding("spacing", "«into» is printed, «in to» is on the page", 2),
		TextFinding("beyond", "a table stands up to 30 px beyond the right edge (2 places): «a»", 0),
		TextFinding("beyond", "a display stands up to 30 px beyond the right edge (2 places): «b»", 0),
	}
	issues, _ := Issues(found)
	var told []string
	for _, one := range issues {
		told = append(told, fmt.Sprintf("%t %s %d %s", one.Harmful, one.Kind, one.Count, one.Text))
	}
	want := []string{
		"true lost 2 «very» is printed and is not on the page",
		"true lost 1 «not» is printed (it is _ good) and is not on the page",
		"true beyond 1 a display stands up to 30 px beyond the right edge (2 places): «b»",
		"false spacing 2 «…» is printed, «…» is on the page",
		"false spacing 1 «into» is printed, «in to» is on the page",
		"false beyond 1 a table stands up to 30 px beyond the right edge (2 places): «a»",
	}
	if !slices.Equal(told, want) {
		t.Errorf("told %q", told)
	}
	if text := Summary(found, nil, 0, false); strings.Contains(text, "formula 0") || !strings.Contains(text, "«II A → IIA» 1") {
		t.Errorf("%s", text)
	}
	if text := Compact(CompactReport{Product: "p", Findings: found, Most: 6000}); strings.Contains(text, "| p\n") || !strings.Contains(text, "II A → IIA x1") {
		t.Errorf("%s", text)
	}
}

func TestCompactTellsSingleWordsOnOneLine(t *testing.T) {
	found := []Finding{
		TextFinding("lost", "«very» is printed (it is _ good) and is not on the page", 1),
		TextFinding("lost", "«"+strings.Repeat("a", 80)+"» is printed (𝑥 _ b) and is not on the page", 4),
		TextFinding("lost", "«twice» is printed (x _ b) and is not on the page", 4),
		TextFinding("lost", "«twice» is printed (y _ b) and is not on the page", 5),
	}
	want := "harmful lost 2: «twice» is printed and is not on the page | p4-5\n" +
		"harmful lost 1 each: page, words is printed (before _ after) and is not on the page | p1 «very» (it is _ good) | p4 «" +
		strings.Repeat("a", 48) + "…(+32)» (x _ b)\n"
	if text := Compact(CompactReport{Product: "p", Findings: found, Most: 6000}); !strings.Contains(text, want) {
		t.Errorf("%s", text)
	}
}

// Before an issue is left out, the quotes of all get shorter.
func TestTheCompactReportNarrowsItsQuotes(t *testing.T) {
	var found []Finding
	for index := range 20 {
		text := fmt.Sprintf("«%s» is printed (a _ b) and is not on the page", strings.Repeat(string(rune('a'+index)), 100))
		found = append(found, TextFinding("lost", text, index+1))
	}
	wide := Compact(CompactReport{Product: "p", Findings: found, Most: 6000})
	narrow := Compact(CompactReport{Product: "p", Findings: found, Most: 1200})
	if !strings.Contains(wide, strings.Repeat("t", 48)+"…(+52)") || len(narrow) > 1200 || strings.Count(narrow, "…(+") != 20 {
		t.Errorf("%d bytes, then %d: %s", len(wide), len(narrow), narrow)
	}
}
