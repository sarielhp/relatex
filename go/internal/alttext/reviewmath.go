package alttext

import (
	"fmt"
	"html"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/sarielhp/relatex/internal/authordir"
	"github.com/sarielhp/relatex/internal/meaningfile"
)

// mathPart is one question of the review page: a formula part, its number on the page, and the name of
// its elements.
type mathPart struct {
	meaningfile.ReviewPart
	id            string
	number, total int
	document      string // the exported page's address, "" when there is none
	next          string // the id of the next part that waits for a decision
}

// name says which question this is and which part it is about, the same way in the heading and in the
// form's group name, so equal parts of two formulas are told apart by ear.
func (p mathPart) name() string {
	text := fmt.Sprintf("Meaning %d of %d: %s", p.number, p.total, html.EscapeString(p.PartText))
	if p.Place != "" {
		text += ", " + p.Place
	}
	return text
}

// documentPage is the address of the conversion's whole page from the directory of the review page.
func documentPage(product, directory string) string {
	for _, name := range []string{"html/index.html", "index.html"} {
		path := filepath.Join(product, filepath.FromSlash(name))
		info, err := os.Stat(path)
		if product == "" || err != nil || info.IsDir() {
			continue
		}
		if relative, err := filepath.Rel(directory, path); err == nil {
			return (&url.URL{Path: filepath.ToSlash(relative)}).String()
		}
	}
	return ""
}

// writeMeanings writes the review page's math section (decision 207, item 7 and its amendment): one
// question for each formula part, in the given order.
func writeMeanings(out *strings.Builder, items []meaningfile.ReviewPart, document string) {
	if len(items) == 0 {
		return
	}
	counts, held := map[string]int{}, 0
	parts := make([]mathPart, len(items))
	next := ""
	for index := len(items) - 1; index >= 0; index-- {
		item := items[index]
		parts[index] = mathPart{ReviewPart: item, id: html.EscapeString(item.Suggestions[0].Entry.ID()), number: index + 1,
			total: len(items), document: document, next: next}
		counts[item.State]++
		if item.State == meaningfile.ReviewDraft {
			next = parts[index].id
			if !item.Exported {
				held++
			}
		}
	}
	out.WriteString("<section id=\"math-meanings\" tabindex=\"-1\" aria-labelledby=\"math-heading\"><h2 id=\"math-heading\">Math meanings to review</h2>\n")
	fmt.Fprintf(out, "<p>Parts to decide: %d, of which %d are held back from the export until you do and come first. "+
		"Not usable now: %d. Decided: %d. They live in <code>%s</code> in the paper directory. Each needs its own decision: "+
		"<em>Tick every draft</em> covers figures only. Your decisions are saved in the same review file as the figures'.</p>\n",
		counts[meaningfile.ReviewDraft], held, counts[meaningfile.ReviewStale], counts[meaningfile.ReviewDone], authordir.MathMeanings)
	if next != "" {
		fmt.Fprintf(out, "<p><span id=\"undecided\">%d undecided.</span> <a class=\"next-undecided\" href=\"#meaning-%s\">Go to the first undecided meaning</a></p>\n",
			counts[meaningfile.ReviewDraft], next)
	}
	// A browser puts earlier answers back by position, so on a page written again they would land on other
	// parts. Chrome asks the form about a list and each input about itself, hence the attribute on all.
	out.WriteString("<form autocomplete=\"off\">\n")
	for _, part := range parts {
		writeMeaning(out, part)
	}
	out.WriteString("</form>\n</section>\n")
}

// writeMeaning writes one part. Its number, its place and how it reads are said in words; the outline
// around the part in the formula only repeats them.
func writeMeaning(out *strings.Builder, part mathPart) {
	fmt.Fprintf(out, "<section class=\"meaning %[1]s\" id=\"meaning-%[2]s\" tabindex=\"-1\" aria-labelledby=\"heading-%[2]s\">"+
		"<h3 id=\"heading-%[2]s\">%[3]s. <span class=\"badge\">Status: <span class=\"state\">%[4]s</span></span></h3>\n",
		part.State, part.id, part.name(), html.EscapeString(part.Label))
	out.WriteString("<dl>")
	if part.Part == "" {
		writeMath(out, part, "Formula", part.Formula, part.FormulaText)
	} else {
		writeMath(out, part, "Formula, with the part outlined", part.Formula, part.FormulaText)
		writeMath(out, part, "Part in question", part.Part, part.PartText)
		writeTerm(out, "Read as written", part.Spoken)
	}
	out.WriteString("</dl>\n")
	writeSuggestions(out, part)
	if part.document != "" && part.Anchor != "" {
		fmt.Fprintf(out, "<p><a href=\"%s#%s\" target=\"_blank\" rel=\"noopener\">See formula %d in the paper (new tab)</a></p>\n",
			html.EscapeString(part.document), html.EscapeString(part.Anchor), part.number)
	}
	if part.Uses > 1 {
		fmt.Fprintf(out, "<p>This formula occurs %d times. One decision covers them all.</p>\n", part.Uses)
	}
	if part.Uses > 0 {
		writeMeaningDecision(out, part)
	}
	writeMeaningCommands(out, part)
	out.WriteString("</section>\n")
}

// writeMath writes a term whose text is a formula, or the plain text when there is no MathML. The page's
// script lets the keyboard scroll a formula wider than the page.
func writeMath(out *strings.Builder, part mathPart, term, mathml, text string) {
	if mathml == "" {
		writeTerm(out, term, text)
		return
	}
	fmt.Fprintf(out, "<dt>%s</dt><dd><div class=\"formula\" data-name=\"Meaning %d, %s\">%s</div></dd>",
		term, part.number, strings.ToLower(term[:1])+term[1:], mathml)
}

// writeSuggestions lists the meanings suggested for the part, best first, each with its evidence in the
// sentence it was quoted from.
func writeSuggestions(out *strings.Builder, part mathPart) {
	out.WriteString("<ol class=\"suggestions\">")
	for _, suggestion := range part.Suggestions {
		entry := suggestion.Entry
		fmt.Fprintf(out, "<li><strong dir=\"auto\">%s</strong> (concept %s, %s confidence; %s)<br>Evidence in the paper: <q dir=\"auto\">%s<strong>%s</strong>%s</q>",
			html.EscapeString(suggestion.Meaning), html.EscapeString(entry.Concept), entry.Confidence, html.EscapeString(suggestion.Label),
			html.EscapeString(suggestion.Before), html.EscapeString(entry.Evidence), html.EscapeString(suggestion.After))
		if entry.DraftedConcept != "" {
			out.WriteString("<br>You wrote this meaning. The model proposed: " + html.EscapeString(entry.DraftedConcept))
		}
		if entry.Model != "" {
			out.WriteString("<br>Drafted by " + html.EscapeString(entry.Model+" on "+entry.Drafted))
		}
		out.WriteString("</li>")
	}
	out.WriteString("</ol>\n")
}

// Values of the part's answers beside the names of its suggestions.
const (
	answerLater   = ""
	answerCorrect = meaningfile.VerdictCorrect
	answerNone    = "none"
)

// answers are the possible answers to a part's question as value and label: later, each suggestion
// that fits, another meaning, none.
func (p mathPart) answers() [][2]string {
	later := map[string]string{meaningfile.ReviewDraft: "Decide later (it stays held back from the export)",
		meaningfile.ReviewStale: "Decide later (nothing is exported for it)", meaningfile.ReviewDone: "Keep my decision"}[p.State]
	if p.State == meaningfile.ReviewDraft && p.Exported {
		later = "Decide later (the draft stays in the export)"
	}
	answers, open := [][2]string{{answerLater, later}}, false
	for _, suggestion := range p.Suggestions {
		open = open || suggestion.Entry.Status != meaningfile.StatusRejected
		if suggestion.Fits && !suggestion.Entry.Settled() {
			answers = append(answers, [2]string{suggestion.Entry.ID(), "It means: " + suggestion.Meaning})
		}
	}
	if len(p.Choices) > 0 {
		answers = append(answers, [2]string{answerCorrect, "It has another meaning, which I choose below"})
	}
	if open {
		answers = append(answers, [2]string{answerNone, "None of these. They are not suggested for this part again"})
	}
	return answers
}

// writeMeaningDecision writes the question as one radio group, so the arrow keys move between the
// answers, and the other meanings it can have. The hidden fields are the entries shown, for the import.
func writeMeaningDecision(out *strings.Builder, part mathPart) {
	id := part.id
	fmt.Fprintf(out, "<fieldset class=\"meaning-decision\"><legend id=\"%s-name\">%s. What does it mean?</legend>\n", id, part.name())
	for _, suggestion := range part.Suggestions {
		fmt.Fprintf(out, "<input type=\"hidden\" autocomplete=\"off\" class=\"shown\" value=\"%s\" data-shown=\"%s\" data-status=\"%s\">\n",
			html.EscapeString(suggestion.Entry.ID()), suggestion.Shown, suggestion.Entry.Status)
	}
	for index, answer := range part.answers() {
		checked := ""
		if answer[0] == answerLater {
			checked = " checked"
		}
		fmt.Fprintf(out, "<p><input type=\"radio\" autocomplete=\"off\" id=\"%[1]s-%[2]d\" name=\"%[1]s\" value=\"%[3]s\"%[4]s> <label for=\"%[1]s-%[2]d\">%[5]s</label></p>\n",
			id, index, html.EscapeString(answer[0]), checked, html.EscapeString(answer[1]))
	}
	if len(part.Choices) > 0 {
		fmt.Fprintf(out, "<label for=\"%[1]s-concept\" id=\"%[1]s-label\">Another meaning</label>\n"+
			"<select id=\"%[1]s-concept\" autocomplete=\"off\" aria-labelledby=\"%[1]s-label %[1]s-name\"><option value=\"\">Choose a meaning</option>\n", id)
		writeChoices(out, "Usual for this notation", part.Choices, true)
		writeChoices(out, "Other meanings", part.Choices, false)
		out.WriteString("</select>\n")
	}
	fmt.Fprintf(out, "<p class=\"error\" id=\"%s-error\" hidden></p>\n<p class=\"moves\">", id)
	if part.next != "" {
		fmt.Fprintf(out, "<a class=\"next-undecided\" href=\"#meaning-%s\">Next undecided meaning</a> ", part.next)
	}
	out.WriteString("<a class=\"to-save\" href=\"#save-review-end\">Go to the Save button</a></p>\n</fieldset>\n")
}

// writeChoices writes one group of the correction list. Each option starts with the concept, so typing
// its first letters finds it.
func writeChoices(out *strings.Builder, label string, choices []meaningfile.ReviewChoice, likely bool) {
	var options strings.Builder
	for _, choice := range choices {
		if choice.Likely == likely {
			fmt.Fprintf(&options, "<option value=\"%[1]s\">%[1]s: %[2]s</option>\n", html.EscapeString(choice.Concept), html.EscapeString(choice.Meaning))
		}
	}
	if options.Len() > 0 {
		out.WriteString("<optgroup label=\"" + label + "\">\n" + options.String() + "</optgroup>\n")
	}
}

// writeMeaningCommands writes the commands that take the same decisions without the page.
func writeMeaningCommands(out *strings.Builder, part mathPart) {
	fmt.Fprintf(out, "<details><summary>Decide meaning %d by command</summary><ul>", part.number)
	for _, suggestion := range part.Suggestions {
		if suggestion.Fits && !suggestion.Entry.Settled() {
			fmt.Fprintf(out, "<li>%s: <code>relatex math confirm %s</code></li>", html.EscapeString(suggestion.Meaning), html.EscapeString(suggestion.Entry.ID()))
		}
	}
	if len(part.Choices) > 0 {
		out.WriteString("<li>Another meaning: <code>relatex math correct " + part.id + " --concept NAME</code></li>")
	}
	out.WriteString("<li>None of these: <code>relatex math reject --all " + part.id + "</code></li></ul></details>\n")
}

// meaningHelp is the math part of the page's help.
const meaningHelp = `<details><summary>How to review math meanings</summary><p>Some notation has more than one meaning, and a screen
reader says the one relatex writes into the formula. For each part, read the suggestions against the sentence quoted from the paper
and choose the one the paper means. If it is another one, choose it from the list: it offers only meanings whose operands the part
shows. If no suggestion is right, choose <em>None of these</em>: the part is read as it is written, and a later draft may suggest
other meanings. <em>Decide later</em> changes nothing. Save the review file and import it like the figures' decisions, then convert again.
relatex never changes a meaning you decided.</p></details>
`

// meaningStyle is the math section's style, added to the page's when it has one.
const meaningStyle = `
section.meaning{border-top:1px solid var(--line);padding:1rem 0}
.formula{overflow-x:auto;padding:.4rem .2rem;color:var(--fg)}
.suggestions li{margin:.4rem 0}.moves a{margin-right:.75rem}
math .` + meaningfile.CoveredClass + `,math.` + meaningfile.CoveredClass + `{outline:2px solid currentColor;outline-offset:2px}
select{font:inherit;max-width:100%;color:var(--fg);background:var(--bg);border:1px solid var(--control)}
select[aria-invalid]{border:2px solid var(--stale)}`
