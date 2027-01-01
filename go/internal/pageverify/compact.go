package pageverify

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// The issues for a language model that is to correct relatex or the paper: plain text, one line for each issue, and
// with it what is needed to find an example in index.html and in the paper.

// CompactReport is what Compact words.
type CompactReport struct {
	Product  string
	Findings []Finding
	Skipped  []Skipped
	// Notes are lines about what else was not compared.
	Notes    string
	Formulas int
	// IDs are the ids of all elements of the page: the ones given are cut to what is unique among them.
	IDs []string
	// Most is how many bytes the text may have. Harmful issues are all told even so.
	Most int
}

const (
	compactRanges = 6
	shortestID    = 8
)

// width is how much of a report each issue gets: examples and signs by number, a sign, a quote and the TeX in letters.
type width struct{ examples, signs, sign, quote, tex int }

// widths are tried in this order until the report fits.
var widths = []width{{2, 12, 30, 48, 60}, {1, 12, 30, 48, 60}, {1, 8, 20, 32, 40}, {1, 5, 14, 22, 30}, {1, 3, 10, 12, 24}}

// Compact is the report in as few words as possible.
func Compact(report CompactReport) string {
	issues, _ := Issues(report.Findings)
	harmful, places := 0, 0
	for index := range issues {
		harmful += btoi(issues[index].Harmful)
		places += issues[index].Count
	}
	var head strings.Builder
	fmt.Fprintf(&head, "%s: web page against printed PDF, %d formulas compared, %d not; %d findings in %d issues, %d harmful\n",
		report.Product, report.Formulas-len(report.Skipped), len(report.Skipped), places, len(issues), harmful)
	head.WriteString(notCompared(report.Skipped, report.Formulas) + report.Notes)
	if len(issues) > 0 {
		head.WriteString("Format: harmful|mild kind count: print vs page | signs xcount | pages | id of the formula in index.html, its TeX\n")
	}
	const more = "More: --json has every finding whole, with id, TeX and its issue; --all lists them as text.\n"
	short := shortIDs(report.IDs)
	for index, wide := range widths {
		lines := compactLines(issues, wide, short)
		size := head.Len() + len(more)
		for _, line := range lines {
			size += len(line.text)
		}
		if size <= report.Most || index == len(widths)-1 {
			return head.String() + fitting(lines, report.Most-head.Len()-len(more)) + more
		}
	}
	return ""
}

// fitting is the lines that fit in so many bytes, all harmful ones first, and how many issues of which kind are left out.
func fitting(lines []compactLine, most int) string {
	var text strings.Builder
	left, kinds := 0, []string(nil)
	for _, line := range lines {
		if left > 0 || !line.harmful && text.Len()+len(line.text) > most {
			left += line.issues
			kinds = append(kinds, line.what)
			continue
		}
		text.WriteString(line.text)
	}
	if left > 0 {
		fmt.Fprintf(&text, "%s left out: %s.\n", counted(left, "mild issue"), strings.Join(kinds, ", "))
	}
	return text.String()
}

func (i *Issue) half() string {
	if i.Harmful {
		return "harmful"
	}
	return "mild"
}

// compactLines words the issues, one line each. Issues of the words that say the same of other words and occur once each
// follow one another on one line: every one of them is told.
func compactLines(issues []Issue, wide width, short func(string) string) (lines []compactLine) {
	at := map[string]int{}
	for index := range issues {
		issue := &issues[index]
		frame, told := issue.frame()
		if !told {
			lines = append(lines, compactLine{issue.line(wide, short), 1, issue.Harmful, fmt.Sprintf("%s %d", issue.Kind, issue.Count)})
			continue
		}
		where, known := at[frame]
		if !known {
			where = len(lines)
			at[frame] = where
			lines = append(lines, compactLine{frame, 0, issue.Harmful, issue.Kind})
		}
		lines[where].issues++
		lines[where].text += issue.place(wide)
	}
	for index := range lines {
		lines[index].text = strings.TrimSuffix(lines[index].text, "\n") + "\n"
	}
	return lines
}

type compactLine struct {
	text    string
	issues  int
	harmful bool
	// what is its kind and count, for a line that is left out.
	what string
}

// frame is what the issues of one line share: kind and sentence without the words; false for what gets its own line.
func (i *Issue) frame() (string, bool) {
	if len(i.own) != 1 || i.own[0].Part != partText || !kindNamed(i.Kind).exact {
		return "", false
	}
	read := sentenceOf(i.Text)
	if len(read.values) != 2 || !strings.HasPrefix(read.values[0], "«") || !strings.HasPrefix(read.values[1], "(") {
		return "", false
	}
	return fmt.Sprintf("%s %s 1 each: page, words%s(before _ after) and%s", i.half(), i.Kind, read.words[1], read.words[2]), true
}

// place is one issue of such a line.
func (i *Issue) place(wide width) string {
	values := sentenceOf(i.Text).values
	around := strings.TrimSuffix(values[1], " and")
	return fmt.Sprintf(" | p%d %s %s", i.own[0].Page, compactWords(values[0], wide.quote), shortened(plainLetters(around), wide.quote))
}

func (i *Issue) line(wide width, short func(string) string) string {
	var text strings.Builder
	fmt.Fprintf(&text, "%s %s %d: %s", i.half(), i.Kind, i.Count, compactWords(i.Text, wide.quote))
	if len(i.Signs) > 1 {
		signs := make([]string, 0, wide.signs)
		for _, one := range i.Signs[:min(wide.signs, len(i.Signs))] {
			signs = append(signs, fmt.Sprintf("%s x%d", shortened(plainLetters(one.Sign), wide.sign), one.Count))
		}
		text.WriteString(" | " + strings.Join(signs, ", ") + moreOf(len(i.Signs)-len(signs), "sign"))
	}
	if pages, left := pageRanges(i.Pages, compactRanges, ","); pages != "" {
		text.WriteString(" | p" + pages + moreOf(left, "page"))
	}
	for _, one := range i.examples(wide.examples) {
		if one.ID != "" {
			fmt.Fprintf(&text, " | %s %s", short(one.ID), one.source(wide.tex))
		}
	}
	return text.String() + "\n"
}

var quoted = regexp.MustCompile(`«[^»]*»`)

// compactWords is a sentence with plain letters and its long quotes cut, with how many signs each lacks.
func compactWords(text string, most int) string {
	return quoted.ReplaceAllStringFunc(plainLetters(text), func(quote string) string {
		return "«" + shortened(unquoted(quote), most) + "»"
	})
}

// plainLetters writes the letters of the mathematical alphabets, four bytes each, as the letters they are.
func plainLetters(text string) string {
	return strings.Map(func(letter rune) rune {
		if letter < 0x1D400 || letter > 0x1D7FF {
			return letter
		}
		plain, _ := utf8.DecodeRuneInString(norm.NFKC.String(string(letter)))
		return plain
	}, text)
}

func shortened(text string, most int) string {
	runes := []rune(text)
	if len(runes) <= most+8 {
		return text
	}
	return fmt.Sprintf("%s…(+%d)", string(runes[:most]), len(runes)-most)
}

func moreOf(count int, noun string) string {
	if count <= 0 {
		return ""
	}
	return " +" + counted(count, "more "+noun)
}

// source is the TeX of the formula around the sign the finding is about; the page's words where no TeX is known.
func (f Finding) source(most int) string {
	if f.TeX == "" {
		return "«" + cutAround([]rune(plainLetters(unbroken(f.name()))), 0, most) + "»"
	}
	tex := unbroken(f.TeX)
	return cutAround([]rune(tex), signInTeX(tex, f.Text), most)
}

// unbroken is a text without its line breaks.
func unbroken(text string) string { return strings.Join(strings.Fields(text), " ") }

// cutAround is so much of a text around a place of it, "…" for what is left out.
func cutAround(text []rune, place, most int) string {
	if len(text) <= most+2 {
		return string(text)
	}
	from := min(max(place-most/2, 0), len(text)-most)
	cut := string(text[from : from+most])
	if from > 0 {
		cut = "…" + cut
	}
	if from+most < len(text) {
		cut += "…"
	}
	return cut
}

// signInTeX is where, in runes, the sign a finding quotes first stands in the TeX source, after the sign it quotes
// next where it does; 0 when it is not found.
func signInTeX(tex, text string) int {
	var quoted []string
	for _, value := range sentenceOf(text).values {
		if sign, ok := strings.CutPrefix(value, "«"); ok {
			quoted = append(quoted, strings.TrimSuffix(sign, "»"))
		}
	}
	if len(quoted) == 0 {
		return 0
	}
	from := 0
	if len(quoted) > 1 {
		if at, end := findSign(tex, quoted[1]); at >= 0 {
			from = end
		}
	}
	at, _ := findSign(tex[from:], quoted[0])
	if at < 0 {
		from = 0
		at, _ = findSign(tex, quoted[0])
	}
	if at < 0 {
		return 0
	}
	return len([]rune(tex[:from+at]))
}

// texNames are the names TeX has for signs a finding may quote; the Greek letters follow by their order in Unicode.
var texNames = map[string][]string{
	"−": {"-"}, "→": {`\to`, `arrow`}, "√": {`\sqrt`}, "∑": {`\sum`}, "∏": {`\prod`}, "∫": {`\int`}, "·": {`\cdot`}, "×": {`\times`},
	"ˆ": {`hat`}, "˜": {`tilde`, `\sim`}, "¯": {`\bar`, `\overline`}, "˙": {`\dot`}, "′": {`'`, `\prime`}, "∗": {`*`, `\ast`},
	"≤": {`\le`}, "≥": {`\ge`}, "∞": {`\infty`}, "∈": {`\in`}, "ϕ": {`\phi`}, "ϵ": {`\epsilon`}, "ε": {`\varepsilon`}, "φ": {`\varphi`},
}

var greekNames = strings.Fields("alpha beta gamma delta epsilon zeta eta theta iota kappa lambda mu nu xi omicron pi rho " +
	"varsigma sigma tau upsilon phi chi psi omega")

// findSign is where a sign, or the first of several, stands in a TeX source and where it ends; -1 when it does not.
func findSign(tex, sign string) (int, int) {
	if at := strings.Index(tex, sign); at >= 0 {
		return at, at + len(sign)
	}
	first, _, _ := strings.Cut(sign, " ")
	names := append([]string{first}, texNames[first]...)
	if letters := []rune(first); len(letters) == 1 {
		if index := int(letters[0]) - 'α'; index >= 0 && index < len(greekNames) {
			names = append(names, `\`+greekNames[index])
		}
		if index := int(letters[0]) - 'Α'; index >= 0 && index < len(greekNames) {
			names = append(names, `\`+strings.ToUpper(greekNames[index][:1])+greekNames[index][1:])
		}
	}
	for _, name := range names {
		if at := strings.Index(tex, name); name != "" && at >= 0 {
			return at, at + len(name)
		}
	}
	return -1, -1
}

// shortIDs cuts an id to its first signs, so many that no other id begins with them.
func shortIDs(ids []string) func(string) string {
	sorted := slices.Compact(slices.Sorted(slices.Values(ids)))
	return func(id string) string {
		at, found := slices.BinarySearch(sorted, id)
		if !found {
			return id
		}
		same := shortestID - 1
		for _, other := range []int{at - 1, at + 1} {
			if other >= 0 && other < len(sorted) {
				same = max(same, common(id, sorted[other]))
			}
		}
		return id[:min(same+1, len(id))]
	}
}

func common(one, other string) int {
	count := 0
	for count < len(one) && count < len(other) && one[count] == other[count] {
		count++
	}
	return count
}
