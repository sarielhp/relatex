package html

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/figdesc"
	"github.com/sarielhp/relatex/internal/mathexport"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// What a bibliography entry is called in the names of the links around it (decision 168, amendment 2026-12-27): the links
// back from an entry, and a citation that shows a year alone. A list of links reads each name without the entry beside it.

var (
	// bracketedLabel is the label an entry without a recorded one prints in front ("[Bei87a] A. Beilinson").
	bracketedLabel = regexp.MustCompile(`^\[([^\[\]]{1,40})\](?: |$)`)
	// throughYear is an entry's text through its first year, the authors and the year of an author-year style.
	throughYear = regexp.MustCompile(`^.*?\p{L}.*?\b((?:19|20)\d\d[a-z]?)\b`)
	// yearCitation is the text of a citation that shows a year alone, or the letter of a second work of that year
	// ("Morin et al. 2008a,b").
	yearCitation = regexp.MustCompile(`^(?:(?:19|20)\d\d[a-z]?|[a-z])$`)
)

// entryCallLength is the most characters of its text an entry is called by, but where two would be called the same.
const entryCallLength = 30

// entryCalls is what each entry is called, by its id: its printed label ("12", "Bei87a", "Munro, 2011"), else its text
// through the year (many authors cut short: "Robertson P., Endl M.… 2015"), and more of the text where two entries have that in common.
// A work in the lists of several chapters has one name in all of them (books/0004).
func (p *Paper) entryCalls() map[int64]string {
	if p.calledEntries != nil {
		return p.calledEntries
	}
	p.calledEntries = map[int64]string{}
	named := map[string]string{}
	shared := map[string]bool{}
	entries := listOf(p.doc.Citations["entries"])
	for _, item := range entries {
		call := p.entryCall(asMap(item))
		p.calledEntries[fetchInt(asMap(item), "id")] = call
		work := entryWork(asMap(item))
		if other, taken := named[call]; taken && other != work {
			shared[call] = true
		}
		named[call] = work
	}
	for _, item := range entries {
		id := fetchInt(asMap(item), "id")
		if text := withoutParentheses(p.entryText(asMap(item))); shared[p.calledEntries[id]] && figdesc.HasText(text) {
			p.calledEntries[id] = cutEntry(text)
		}
	}
	return p.calledEntries
}

// entryWork is the work an entry is of: its key, or the entry itself where it has none.
func entryWork(entry map[string]any) string {
	if key, _ := entry["key"].(string); key != "" {
		return "key " + key
	}
	return "entry " + toS(entry["id"])
}

// withoutParentheses is a text without its parentheses, its spaces collapsed: axe takes what stands in them for no part of a
// name, and so misses the year the link shows in "Smith, A. (2020)".
func withoutParentheses(text string) string {
	return strings.Join(strings.Fields(strings.NewReplacer("(", " ", ")", "").Replace(text)), " ")
}

// entryCall is what one entry is called by itself.
func (p *Paper) entryCall(entry map[string]any) string {
	number, _ := entry["number"].(string)
	if number = withoutParentheses(number); figdesc.HasText(number) {
		return cutEntry(number)
	}
	text := withoutParentheses(p.entryText(entry))
	if label := bracketedLabel.FindStringSubmatch(text); label != nil && figdesc.HasText(label[1]) {
		return label[1]
	}
	through := throughYear.FindStringSubmatch(text)
	switch {
	case through != nil && len([]rune(through[0])) <= entryCallLength:
		return through[0]
	case through != nil:
		return cutWords(text, entryCallLength) + " " + through[1]
	case !figdesc.HasText(text):
		return toS(entry["key"])
	}
	return cutWords(text, entryCallLength)
}

// yearName names a citation that shows a year alone by what its entry is called where that holds the year as a word
// ("Munro, 2011", what a link of authors and year shows), else by it after the year ("Reference b: Morin J., et al., 2008b").
func (p *Paper) yearName(entry map[string]any, shown string) citationLabel {
	call := p.entryCalls()[fetchInt(entry, "id")]
	number, _ := entry["number"].(string)
	name := citationLabel{name: call, excerpt: !figdesc.HasText(number)}
	if !slices.Contains(strings.FieldsFunc(call, notLetterOrNumber), shown) {
		name.name = "Reference " + shown + ": " + call
	}
	return name
}

func notLetterOrNumber(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) }

// spanWords is what a span of an entry adds to its text: its own text, a formula in its linear form.
func (p *Paper) spanWords(span *paperdoc.Span) string {
	if span.Text != nil {
		return *span.Text
	}
	if span.Type != "math" || span.Node == nil {
		return ""
	}
	node := p.node(*span.Node)
	if node == nil || node.MathML == nil {
		return ""
	}
	return mathexport.AltText(mathexport.ParsePaper(*node.MathML))
}
