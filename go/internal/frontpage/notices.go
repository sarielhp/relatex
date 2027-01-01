package frontpage

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// The notices of the first printed page, what its head and foot say: a preprint number, where the paper appeared, its licence
// (decision 016, amendments 2 and 3). The web page shows them, and the tagged PDF reads the same ones at its end.

var (
	// folio is the page's number, alone or beside a notice.
	folio = regexp.MustCompile(`(?i)(?:^|\s+)(?:Article number,\s*)?(?:page\s+1\s+of\s+\d+|1\s+of\s+\d+|p-1|1)$`)
	// brokenLogo is the LaTeX logo, whose letters TeX sets one by one.
	brokenLogo = regexp.MustCompile(`\bL\x00A\x00T\x00E\x00X`)
	noticeWord = regexp.MustCompile(`[\p{L}\p{N}]+`)
)

// headWords are the words a running head has beside a title and names.
var headWords = []string{"and", "et", "al"}

// copyrightSource are the decorations of the copyright block, which is printed as a note at the foot of the first page.
const copyrightSource = "acmart-copyright"

// HeadNotices are the notices of the first page's head and foot, FootNotices those of the copyright block, each with the
// decorations it comes from. names are the title and the authors' names, whose repetition is no notice.
func HeadNotices(rows []Decoration, names []string) (notices []string, from []Decoration) {
	return noticesOf(rows, names, func(row Decoration) bool { return row.Source != copyrightSource })
}

// FootNotices are the notices of the copyright block, which is printed as a note at the foot of the first page.
func FootNotices(rows []Decoration, names []string) (notices []string, from []Decoration) {
	return noticesOf(rows, names, func(row Decoration) bool { return row.Source == copyrightSource })
}

func noticesOf(rows []Decoration, names []string, wanted func(Decoration) bool) (notices []string, from []Decoration) {
	known := map[string]bool{}
	for _, word := range append(noticeWord.FindAllString(strings.ToLower(strings.Join(names, " ")), -1), headWords...) {
		known[word] = true
	}
	from = slices.DeleteFunc(slices.Clone(rows), func(row Decoration) bool { return !wanted(row) || !onFirstPage(row) })
	return noticeTexts(from, known), from
}

// onFirstPage is whether a decoration is one of the first page's notices: a text behind the page only in small print.
func onFirstPage(row Decoration) bool {
	return row.Page == 1 && (row.Source != "background" || smallPrint(row))
}

// NoticeForm is a piece of a notice without the page's number beside it.
func NoticeForm(text string) string {
	return strings.TrimSpace(folio.ReplaceAllString(strings.TrimLeft(text, ":, "), ""))
}

// noticeTexts are the notices of the first page in print order. known are the words of the title and the names.
func noticeTexts(rows []Decoration, known map[string]bool) []string {
	pieces := []string{}
	for _, row := range rows {
		if onFirstPage(row) {
			pieces = append(pieces, strings.Join(strings.Fields(row.Text), " "))
		}
	}
	joined := brokenLogo.ReplaceAllString(strings.Join(pieces, "\x00"), "LaTeX")
	joined = strings.ReplaceAll(joined, "©\x00", "© ")
	notices := []string{}
	for text := range strings.SplitSeq(joined, "\x00") {
		text = NoticeForm(text)
		if repeatsTitle(text, known) || slices.Contains(notices, text) {
			continue
		}
		notices = append(notices, text)
	}
	return notices
}

// smallPrintSP is the largest size of a notice, 12 points.
const smallPrintSP = 12 << 16

// smallPrint is whether a text behind the page is set as small as a notice (papers5/1421: the copyright of the IEEE); a watermark is
// larger.
func smallPrint(row Decoration) bool {
	return len(row.Runs) > 0 && !slices.ContainsFunc(row.Runs, func(run DecorationRun) bool {
		return !run.HasStyle || run.Style == nil || run.Style.SizeSP > smallPrintSP
	})
}

// repeatsTitle is whether a text has no words but those of the title and the names, or none at all.
func repeatsTitle(text string, known map[string]bool) bool {
	if !strings.ContainsFunc(text, unicode.IsLetter) {
		return true
	}
	return !slices.ContainsFunc(noticeWord.FindAllString(strings.ToLower(text), -1), func(word string) bool { return !known[word] })
}
