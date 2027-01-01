package pageverify

import (
	"fmt"
	"slices"
	"strings"
)

// The issues in plain words, for a reader.

// How much of an issue is shown unless all is asked for.
const (
	exampleCount = 3
	signsShown   = 8
	signMost     = 30
	rangeCount   = 8
)

// Summary is the findings in words, one issue at a time: the harmful ones first, each with its count, the signs it
// concerns, its pages and a few examples (all of its findings when all), and a last line with the totals.
func Summary(found []Finding, skipped []Skipped, formulas int, all bool) string {
	issues, _ := Issues(found)
	var text strings.Builder
	harmful, places, kinds := 0, 0, []string{}
	for index := range issues {
		issue := &issues[index]
		if index == 0 || issue.Harmful != issues[index-1].Harmful {
			text.WriteString(halfTitle(issue.Harmful))
		}
		issue.write(&text, all)
		harmful += btoi(issue.Harmful)
		places += issue.Count
		if !slices.Contains(kinds, issue.Kind) {
			kinds = append(kinds, issue.Kind)
		}
	}
	fmt.Fprintf(&text, "Compared the words and %s of the page with the PDF: %s", counted(formulas, "formula"), counted(places, "finding"))
	if len(issues) > 0 {
		fmt.Fprintf(&text, " of %s in %s, %d harmful", counted(len(kinds), "kind"), counted(len(issues), "issue"), harmful)
	}
	text.WriteString(".\n")
	text.WriteString(notCompared(skipped, formulas))
	return text.String()
}

func halfTitle(harmful bool) string {
	if harmful {
		return "HARMFUL: a reader may miss something or take it for something else\n"
	}
	return "MILD: it only looks otherwise than printed\n"
}

func (i *Issue) write(text *strings.Builder, all bool) {
	fmt.Fprintf(text, "  %s (%s), %s: %s\n", kindNamed(i.Kind).title, i.Kind, times(i.Count), i.Text)
	most, ranges := signsShown, rangeCount
	if all {
		most, ranges = len(i.Signs), len(i.Pages)
	}
	if len(i.Signs) > 1 {
		signs := make([]string, 0, most)
		for _, one := range i.Signs[:min(most, len(i.Signs))] {
			sign := one.Sign
			if !all {
				sign = shortened(sign, signMost)
			}
			signs = append(signs, fmt.Sprintf("«%s» %d", sign, one.Count))
		}
		fmt.Fprintf(text, "    signs: %s%s\n", strings.Join(signs, ", "), leftOut(len(i.Signs)-len(signs)))
	}
	if pages, more := pageRanges(i.Pages, ranges, ", "); pages != "" {
		fmt.Fprintf(text, "    pages: %s%s\n", pages, leftOut(more))
	}
	if i.Kind == formulaGone || i.own[0].Part == partText && len(i.own) == 1 {
		return
	}
	shown := i.own
	if !all {
		shown = i.examples(exampleCount)
	}
	for _, one := range shown {
		parts := []string{one.where()}
		if one.Text != i.Text {
			parts = append(parts, one.Text)
		}
		if told := strings.TrimPrefix(strings.Join(parts, ": "), ": "); told != "" {
			text.WriteString("    " + told + "\n")
		}
	}
	if more := len(i.own) - len(shown); more > 0 {
		fmt.Fprintf(text, "    and %d more (--all or --json lists them)\n", more)
	}
}

// name is the formula in one line, to find it by.
func (f Finding) name() string {
	if f.Words != "" {
		return f.Words
	}
	return f.Shown
}

func leftOut(count int) string {
	if count <= 0 {
		return ""
	}
	return fmt.Sprintf(" and %d more (--all or --json lists them)", count)
}

func times(count int) string {
	if count == 1 {
		return "once"
	}
	return fmt.Sprintf("%d times", count)
}

// notCompared is the line that tells how many formulas nothing is known of, and why; "" when all were compared.
func notCompared(skipped []Skipped, formulas int) string {
	if len(skipped) == 0 {
		return ""
	}
	count := map[string]int{}
	var reasons []string
	for _, one := range skipped {
		if count[one.Reason] == 0 {
			reasons = append(reasons, one.Reason)
		}
		count[one.Reason]++
	}
	told := make([]string, len(reasons))
	for index, reason := range reasons {
		told[index] = fmt.Sprintf("%d because %s", count[reason], reason)
	}
	return fmt.Sprintf("%d of %s could not be compared: %s.\n", len(skipped), counted(formulas, "formula"), strings.Join(told, "; "))
}

// where is the place of a finding: its printed page where that is known, and its formula.
func (f Finding) where() string {
	var parts []string
	if f.Page > 0 {
		parts = append(parts, fmt.Sprintf("page %d", f.Page))
	}
	if f.Part != partText {
		parts = append(parts, fmt.Sprintf("formula %d", f.Formula))
	}
	text := strings.Join(parts, ", ")
	if name := f.name(); name != "" && f.Kind != formulaGone {
		text += " «" + name + "»"
	}
	return text
}

func counted(count int, noun string) string {
	if count == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", count, noun)
}
