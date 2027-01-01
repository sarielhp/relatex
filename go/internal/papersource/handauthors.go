package papersource

import (
	"regexp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// Authors set by hand (decision 248): a paper without \author prints their names under its title. A line that holds personal names and nothing
// else, but for the raised marks of their affiliations, names the authors; a missed author is better than a wrong one.

// noName are words that stand in no name of a person: of institutions, places, dates and titles.
var noName = regexp.MustCompile(`(?i)\b(?:universi\w*|institu\w*|dep(?:artmen)?t|departamento|dipartimento|school|college|faculty|laborator\w*|lab|cent(?:er|re|ro)|academy|` +
	`collaboration|group|team|research|inc|ltd|corp|hospital|street|avenue|road|city|state|north|south|east|west|new|united|` +
	`draft|version|preprint|abstract|introduction|contents|keywords|received|accepted|revised|submitted|appendix|part|chapter|notes?|lectures?|` +
	`january|february|april|june|july|august|september|october|november|december|the|an|of|on|for|in|with|to|from|by|at|via|and|or|is|are)\b`)

var (
	nameWord     = regexp.MustCompile(`\A\p{Lu}[\p{L}\p{M}'’-]+\z`)
	nameInitials = regexp.MustCompile(`\A(?:\p{Lu}\.-?)+\z`)
	nameParticle = regexp.MustCompile(`\A(?:de|da|di|del|della|der|den|van|von|la|le|el|al|bin|ibn|dos|do|du|ter|ten|y)\z`)
	betweenNames = regexp.MustCompile(`[,;&•·]| and `)
	institution  = regexp.MustCompile(`(?i)universi|institu|departament|department|dipartimento|school|college|faculty|laborator|cent(?:er|re|ro)\b|academy|@`)
)

const (
	minNameWords, maxNameWords = 2, 5
	// maxAffiliations are the most lines between the title and the last line of names.
	maxAffiliations = 24
)

// authorsByHand are the names under the title of a document that declares no authors.
func authorsByHand(document *paperdoc.Document) []string {
	record, ok := document.FrontmatterRecord()
	if declared, _ := record["authors"].([]any); !ok || len(declared) > 0 || document.Frontmatter == nil || onScreen(document.PageGeometry) {
		return nil
	}
	lines := underTitle(document)
	if len(lines) == 0 {
		return nil
	}
	first, marked := namesOf(lines[0])
	if len(first) == 0 || len(first) == 1 && !marked && (len(lines) < 2 || !institution.MatchString(wordsOfNode(lines[1]))) {
		return nil
	}
	names, set := first, typeOf(lines[0])
	for _, line := range lines[1:] {
		more, _ := namesOf(line)
		if other := typeOf(line); other.size == set.size && slices.Equal(other.fonts, set.fonts) {
			names = append(names, more...)
		}
	}
	return names
}

// underTitle are the paragraphs with words from the title on, up to the first that is a text or no paragraph.
func underTitle(document *paperdoc.Document) []*paperdoc.Node {
	title := document.Frontmatter.TitleBlocks
	if len(title) == 0 {
		return nil
	}
	var lines []*paperdoc.Node
	for _, id := range document.MainBlockOrder[slices.Index(document.MainBlockOrder, title[len(title)-1])+1:] {
		node := document.Nodes[id]
		if node == nil || beforeTitle(node) {
			continue
		}
		if !onlyWords(node) || isText(node) || noTitle.MatchString(wordsOfNode(node)) || len(lines) == maxAffiliations {
			break
		}
		lines = append(lines, node)
	}
	return lines
}

// isText tells a long paragraph that is neither an affiliation nor a list of names.
func isText(node *paperdoc.Node) bool {
	words := wordsOfNode(node)
	if len([]rune(words)) < longText || institution.MatchString(words) {
		return false
	}
	names, _ := namesOf(node)
	return len(names) == 0
}

func wordsOfNode(node *paperdoc.Node) string {
	var text strings.Builder
	for _, span := range node.Content {
		text.WriteString(textOfSpan(span))
	}
	return strings.Join(strings.Fields(text.String()), " ")
}

// namesOf reads a line of names, nil when it holds anything else; marked tells that a raised mark follows one. A line that begins with a mark
// is an affiliation.
func namesOf(node *paperdoc.Node) (names []string, marked bool) {
	var text strings.Builder
	for _, span := range node.Content {
		if span.Type != "text" || span.Script != nil {
			if strings.TrimSpace(text.String()) == "" {
				return nil, false
			}
			text.WriteString(",")
			marked = true
			continue
		}
		text.WriteString(textOfSpan(span))
	}
	line := strings.Join(strings.Fields(text.String()), " ")
	for _, part := range betweenNames.Split(line+" ", -1) {
		part = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(part), "and "))
		if part == "" {
			continue
		}
		if !isName(part) {
			return nil, false
		}
		names = append(names, part)
	}
	return names, marked
}

// isName tells two to five words of a person's name: capitalized ones and initials, with de, van and the like between them.
func isName(text string) bool {
	words := strings.Fields(text)
	if len(words) < minNameWords || len(words) > maxNameWords || noName.MatchString(text) || !nameWord.MatchString(words[len(words)-1]) {
		return false
	}
	for at, word := range words {
		if !nameWord.MatchString(word) && !nameInitials.MatchString(word) && (at == 0 || !nameParticle.MatchString(word)) {
			return false
		}
	}
	return true
}

// inferAuthors records the authors set by hand and says so.
func (s *Source) inferAuthors(document *paperdoc.Document) {
	if document == nil {
		return
	}
	names := authorsByHand(document)
	if len(names) == 0 {
		return
	}
	document.SetInferredAuthors(names)
	if s.diagnostics != nil {
		s.diagnostics.Add("author.inferred", "no \author is declared: the names under the title are taken as the authors: "+strings.Join(names, ", "), nil)
	}
}
