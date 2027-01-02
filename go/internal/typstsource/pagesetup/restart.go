package pagesetup

import (
	"strconv"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// A supplement whose page numbers start again under a prefix (\pagenumbering{arabic}, \thepage S\arabic{page}): LaTeX's pages
// read S1, S2, …, which Typst's page counter alone cannot follow. The block that opens the page numbered S1 starts a new page,
// resets the counter and sets the prefix the folios print.

const (
	folioDisplay  = "#context counter(page).display()"
	prefixState   = `state("ltd-folio", "")`
	folioPrefixed = "#context (" + prefixState + ".get() + str(counter(page).get().first()))"
)

// prefixedRestart is the page from which every page's number is one prefix before 1, 2, …, and that prefix; page 0 for none.
func prefixedRestart(labels map[int64]string) (page int, prefix string) {
	for at, label := range labels {
		head, found := strings.CutSuffix(strings.TrimSpace(label), "1")
		if !found || at < 2 || head == "" || strings.IndexFunc(head, unicode.IsDigit) >= 0 {
			continue
		}
		if runsTo(labels, at, head) && !strings.HasPrefix(labels[at-1], head) {
			return int(at), head
		}
	}
	return 0, ""
}

// runsTo tells whether the pages from first to the last are numbered head1, head2, …
func runsTo(labels map[int64]string, first int64, head string) bool {
	last := first
	for at := range labels {
		last = max(last, at)
	}
	for at := first; at <= last; at++ {
		if strings.TrimSpace(labels[at]) != head+strconv.FormatInt(at-first+1, 10) {
			return false
		}
	}
	return true
}

// countFromRestart finds the block that opens the prefixed pages and lets the heads and feet print the prefix. Only folios that
// count from the document's first page are read so: a shifted number or a page total keeps its own form.
func countFromRestart(s *PageSetup, document *paperdoc.Document, printed *PrintedPages) {
	bands := []*string{&s.headerExpr, &s.footerExpr}
	if s.Heads != nil {
		bands = append(bands, &s.Heads.header, &s.Heads.footer)
	}
	if document == nil || s.FolioOffset != 0 || !printsFolio(bands) {
		return
	}
	page, prefix := prefixedRestart(documentPageNumbers(document))
	if s.restartBlock = openingBlock(document, printed, page); s.restartBlock == "" {
		return
	}
	s.restartPrefix = prefix
	for _, band := range bands {
		*band = strings.ReplaceAll(*band, folioDisplay, folioPrefixed)
	}
}

func printsFolio(bands []*string) bool {
	for _, band := range bands {
		if strings.Contains(*band, "counter(page).final()") {
			return false
		}
	}
	for _, band := range bands {
		if strings.Contains(*band, folioDisplay) {
			return true
		}
	}
	return false
}

// openingBlock is the first block printed from the page on, when it starts on that page and no list, float or theorem holds it
// (Typst breaks no page inside one); "" otherwise.
func openingBlock(document *paperdoc.Document, printed *PrintedPages, page int) string {
	if page == 0 {
		return ""
	}
	held := map[string]bool{}
	for _, id := range document.MainBlockOrder {
		node := document.Nodes[id]
		if node == nil {
			continue
		}
		if pages := printed.Of(id); !held[id] && len(pages) > 0 && pages[0] >= page && node.Type != "section" {
			if pages[0] == page {
				return id
			}
			return ""
		}
		if held[id] || node.Type != "section" && node.Type != "document" {
			for _, child := range node.Children {
				held[child] = true
			}
		}
	}
	return ""
}

// AtRestart puts the new page and the restarted count before the output of the block that opens the prefixed pages.
func (s PageSetup) AtRestart(id, output string) string {
	if id != s.restartBlock || id == "" || output == "" {
		return output
	}
	count := "#counter(page).update(1)\n#" + prefixState + ".update(" + strconv.Quote(s.restartPrefix) + ")"
	if first, rest, found := strings.Cut(output, "\n"); found && strings.HasPrefix(first, "#pagebreak(") {
		return first + "\n" + count + "\n" + rest
	}
	return "#pagebreak(weak: true)\n" + count + "\n" + output
}

// beforeRestart is the pages ahead of the prefixed ones, where there are two at least and a block opens the prefixed pages: the
// heads and feet are read off them, as the prefixed folios would otherwise vote for a count shifted against the page.
func beforeRestart(pages []LayoutPage, document *paperdoc.Document, printed *PrintedPages, labels map[int64]string) []LayoutPage {
	page, _ := prefixedRestart(labels)
	if page < 3 || page > len(pages) || openingBlock(document, printed, page) == "" {
		return pages
	}
	return pages[:page-1]
}
