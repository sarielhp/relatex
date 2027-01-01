package pageverify

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The findings put together: one issue is one difference between print and page, wherever it occurs.

// Issue is all findings that say the same of other signs or other formulas.
type Issue struct {
	Number  int    `json:"issue"`
	Harmful bool   `json:"harmful"`
	Kind    string `json:"kind"`
	// Text is the sentence of the findings: «…» stands for signs that differ, and 0.42-0.48 for the numbers.
	Text string `json:"text"`
	// Count is how often it occurs, a word whose letters all differ in one way counted once; Findings counts each letter.
	Count    int `json:"count"`
	Findings int `json:"findings"`
	// Signs are the signs it concerns, the most frequent first.
	Signs []SignCount `json:"signs"`
	Pages []int       `json:"pages"`
	IDs   []string    `json:"ids"`

	own []Finding
}

// SignCount is how often an issue concerns a sign.
type SignCount struct {
	Sign  string `json:"sign"`
	Count int    `json:"count"`
}

// sentencePart finds what may differ between two findings of one issue: a quoted sign, the words around a lost or
// added one («before _ after» in brackets), the number of an equation, a measure.
var sentencePart = regexp.MustCompile(`\(.* _ .*\) and\b|«[^»]*»|\bthe number \S+|-?\d+(?:\.\d+)?`)

const shownFrom = "on the page"

// sentence is the text of a finding in its parts: words has one part more than values.
type sentence struct {
	words, values []string
}

func sentenceOf(text string) sentence {
	var read sentence
	last := 0
	for _, place := range sentencePart.FindAllStringIndex(text, -1) {
		read.words = append(read.words, plural(text[last:place[0]]))
		read.values = append(read.values, text[place[0]:place[1]])
		last = place[1]
	}
	read.words = append(read.words, plural(text[last:]))
	return read
}

// plural words "1 sign" as "3 signs" is: the count is a value.
func plural(words string) string {
	if rest, ok := strings.CutPrefix(words, " sign"); ok && !strings.HasPrefix(rest, "s") {
		return " signs" + rest
	}
	return words
}

// shape is what the sentences of one issue share: the words, and whether the page has more or less than print. When
// exact, it is the values too, but for the words around.
func (s sentence) shape(exact bool) string {
	var inPrint, onPage []float64
	var text strings.Builder
	for index, words := range s.words {
		text.WriteString(words)
		if index == len(s.values) {
			break
		}
		text.WriteString("\x00")
		if exact && !strings.HasPrefix(s.values[index], "(") {
			text.WriteString(s.values[index])
		}
		value, err := strconv.ParseFloat(s.values[index], 64)
		if err != nil {
			continue
		}
		if strings.Contains(text.String(), shownFrom) {
			onPage = append(onPage, value)
		} else {
			inPrint = append(inPrint, value)
		}
	}
	if printed, shown, ok := s.pair(); ok {
		fmt.Fprintf(&text, "\x00%+d", cmp.Compare(strings.Count(shown, " "), strings.Count(printed, " ")))
	}
	for index := range min(len(inPrint), len(onPage)) {
		fmt.Fprintf(&text, "\x00%+d", cmp.Compare(onPage[index], inPrint[index]))
	}
	return text.String()
}

// pair is what is printed and what the page has of a sentence that names both: «II A» is printed, «IIA» is on the page.
func (s sentence) pair() (printed, onPage string, ok bool) {
	if len(s.values) != 2 || s.words[1] != " is printed, " {
		return "", "", false
	}
	return unquoted(s.values[0]), unquoted(s.values[1]), true
}

func unquoted(value string) string { return strings.TrimSuffix(strings.TrimPrefix(value, "«"), "»") }

// asTold is the finding as it is told: a letter of a word that differs in one way is told as the word.
func asTold(one Finding) Finding {
	if len([]rune(one.word)) > 1 {
		one.Text = "«" + one.word + "» " + one.state
	}
	return one
}

// Issues puts the findings together: the harmful issues first, in each half the most frequent first. For each finding
// it gives the number of its issue.
func Issues(found []Finding) ([]Issue, []int) {
	at := map[string]int{}
	issues := []Issue{}
	groups := make([]int, len(found))
	for index, one := range found {
		kind, told := kindNamed(one.Kind), asTold(one)
		key := one.Kind + "\x00" + sentenceOf(told.Text).shape(kind.exact)
		group, known := at[key]
		if !known {
			group = len(issues)
			at[key] = group
			issues = append(issues, Issue{Kind: one.Kind, Harmful: kind.harmful && (kind.mild == "" || !strings.Contains(told.Text, kind.mild))})
		}
		groups[index] = group
		issues[group].own = append(issues[group].own, one)
	}
	order := make([]int, len(issues))
	for index := range issues {
		order[index] = index
		issues[index].tell()
	}
	slices.SortStableFunc(order, func(a, b int) int {
		if issues[a].Harmful != issues[b].Harmful {
			return cmp.Compare(btoi(issues[b].Harmful), btoi(issues[a].Harmful))
		}
		return cmp.Compare(issues[b].Count, issues[a].Count)
	})
	sorted, numbers := make([]Issue, len(issues)), make([]int, len(issues))
	for index, group := range order {
		numbers[group] = index + 1
		sorted[index] = issues[group]
		sorted[index].Number = index + 1
	}
	for index, group := range groups {
		groups[index] = numbers[group]
	}
	return sorted, groups
}

func btoi(is bool) int {
	if is {
		return 1
	}
	return 0
}

// tell fills in what the findings of an issue say together.
func (i *Issue) tell() {
	i.Findings = len(i.own)
	i.own = grouped(i.own)
	i.Count = len(i.own)
	i.Text = sharedText(i.own)
	i.Signs = signsOf(i.own)
	for _, one := range i.own {
		if one.Page > 0 && !slices.Contains(i.Pages, one.Page) {
			i.Pages = append(i.Pages, one.Page)
		}
		if one.ID != "" && !slices.Contains(i.IDs, one.ID) {
			i.IDs = append(i.IDs, one.ID)
		}
	}
	slices.Sort(i.Pages)
}

// sharedText is the one sentence of findings of one shape.
func sharedText(own []Finding) string {
	first := sentenceOf(own[0].Text)
	values := make([][]string, len(first.values))
	for _, one := range own {
		for index, value := range sentenceOf(one.Text).values {
			if index < len(values) && !slices.Contains(values[index], value) {
				values[index] = append(values[index], value)
			}
		}
	}
	var text strings.Builder
	for index, words := range first.words {
		text.WriteString(words)
		if index < len(values) {
			text.WriteString(oneValue(values[index]))
		}
	}
	return text.String()
}

// oneValue is the value the findings share, or what stands for all of them: «…» or a range.
func oneValue(values []string) string {
	if len(values) == 1 {
		return values[0]
	}
	if strings.HasPrefix(values[0], "«") {
		return "«…»"
	}
	if strings.HasPrefix(values[0], "(") {
		return "and"
	}
	if strings.HasPrefix(values[0], "the number") {
		return "the number (…)"
	}
	slices.SortFunc(values, func(a, b string) int { return cmp.Compare(measure(a), measure(b)) })
	return values[0] + "-" + values[len(values)-1]
}

func measure(value string) float64 {
	number, _ := strconv.ParseFloat(value, 64)
	return number
}

// signsOf are the signs the findings are about: what each quotes first, or the number it names.
func signsOf(own []Finding) []SignCount {
	counts := []SignCount{}
	for _, one := range own {
		sign := signOf(one)
		if sign == "" {
			continue
		}
		at := slices.IndexFunc(counts, func(count SignCount) bool { return count.Sign == sign })
		if at < 0 {
			counts = append(counts, SignCount{sign, 0})
			at = len(counts) - 1
		}
		counts[at].Count++
	}
	slices.SortStableFunc(counts, func(a, b SignCount) int { return cmp.Compare(b.Count, a.Count) })
	return counts
}

func signOf(one Finding) string {
	told := sentenceOf(one.Text)
	if printed, onPage, ok := told.pair(); ok {
		return printed + " → " + onPage
	}
	for _, value := range told.values {
		if strings.HasPrefix(value, "«") {
			return unquoted(value)
		}
		if sign, ok := strings.CutPrefix(value, "the number "); ok {
			return sign
		}
	}
	return ""
}

// examples are findings of the issue to look at, of different signs as long as there are some.
func (i *Issue) examples(count int) []Finding {
	var kept, others []Finding
	seen := map[string]bool{}
	for _, one := range i.own {
		if sign := signOf(one); !seen[sign] {
			seen[sign] = true
			kept = append(kept, one)
		} else {
			others = append(others, one)
		}
	}
	kept = append(kept, others...)
	return kept[:min(count, len(kept))]
}

// pageRanges words pages as "2-9, 31": the first ranges, and how many pages are left out.
func pageRanges(pages []int, most int, between string) (string, int) {
	var ranges []string
	for start := 0; start < len(pages); {
		end := start
		for end+1 < len(pages) && pages[end+1] == pages[end]+1 {
			end++
		}
		if len(ranges) == most {
			return strings.Join(ranges, between), len(pages) - start
		}
		text := strconv.Itoa(pages[start])
		if end > start {
			text += "-" + strconv.Itoa(pages[end])
		}
		ranges = append(ranges, text)
		start = end + 1
	}
	return strings.Join(ranges, between), 0
}
