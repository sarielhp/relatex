package html

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/frontpage"
	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/stylemodel"
)

// What the first printed page says at its head and foot (a preprint number, where the paper appeared, its license) stands in small
// print in the page's banner, before the main text (decision 016, amendment 2). Page numbers and running heads that repeat
// the title or the authors are left out, and so are the notices of every later page.

var (
	// webAddress is a printed address, without the period or bracket after it.
	webAddress = regexp.MustCompile(`https?://[^\s<>"]*[^\s<>".,;:)\]]`)
	// namedPlace is such an address, or a DOI printed as one: the letters DOI and its number.
	namedPlace = regexp.MustCompile(webAddress.String() + `|(?i:\bdoi:?\s*)(10\.\d{4,9}/[^\s<>"]*[^\s<>".,;:)\]])`)
)

// firstPageNotices is the banner's block of the first page's notices, those of its head and foot; empty when it has none.
func (p *Paper) firstPageNotices() string {
	return p.noticeBlock("From the first printed page", frontpage.HeadNotices)
}

// pageFooter is the block of the copyright notices, after the text and its notes, where the first page prints them at its
// foot (decision 016, amendment 3); empty when it has none.
func (p *Paper) pageFooter() string {
	block := p.noticeBlock("From the foot of the first printed page", frontpage.FootNotices)
	switch {
	case block == "":
		return ""
	case p.english():
		return `<footer class="print-foot">` + block + "</footer>"
	}
	return `<footer class="print-foot" lang="en">` + block + "</footer>"
}

// noticeBlock is the block of the first page's notices of the decorations choose takes: each notice a paragraph, its
// pictures before its text; a picture whose decoration has no notice of its own words stands alone.
func (p *Paper) noticeBlock(label string, choose func([]frontpage.Decoration, []string) ([]string, []frontpage.Decoration)) string {
	notices, rows := choose(p.printedFurniture())
	pictures := p.noticePictures(rows, notices)
	var html strings.Builder
	for index, notice := range notices {
		html.WriteString("<p>" + pictures[index] + markNotice(notice, rows) + "</p>")
	}
	if alone := pictures[len(notices)]; alone != "" {
		html.WriteString("<p>" + alone + "</p>")
	}
	if html.Len() == 0 {
		return ""
	}
	return `<div class="print-notices" role="note" aria-label="` + label + `">` + html.String() + "</div>"
}

// noticePictures are the pictures of the rows by the notice that holds each row's words, those of no notice last.
func (p *Paper) noticePictures(rows []frontpage.Decoration, notices []string) []string {
	found := make([]string, len(notices)+1)
	for _, row := range rows {
		at := slices.IndexFunc(notices, func(notice string) bool { return holds(notice, row) })
		if at < 0 {
			at = len(notices)
		}
		for _, image := range row.Images {
			found[at] += p.noticePicture(image) + " "
		}
	}
	return found
}

// noticePicture is a picture of a notice at its printed size, inside its link.
func (p *Paper) noticePicture(image frontpage.DecorationImage) string {
	span := &paperdoc.Span{Type: "image", Asset: &image.Asset, Placement: image.Placement}
	markup := `<img data-width-sp="` + toS(image.WidthSP) + `" data-height-sp="` + toS(image.HeightSP) +
		`" src="` + htmlkit.Escape(p.figurePath(span)) + `" style="width:` + htmlkit.Pixels(image.WidthSP) + "px;height:" +
		htmlkit.Pixels(image.HeightSP) + `px" alt="` + htmlkit.Escape(image.Alt) + `"/>`
	if image.Href == "" {
		return markup
	}
	return anchor(image.Href) + markup + "</a>"
}

func anchor(href string) string {
	return `<a href="` + htmlkit.Escape(href) + `" rel="noopener noreferrer">`
}

// noticeMark is how one character of a notice is shown: in which link, and in italic or bold type.
type noticeMark struct {
	href         string
	link         int
	italic, bold bool
}

// markNotice is a notice in HTML with the links its decorations record, a link to each further address it prints, and
// their italic and bold words.
func markNotice(notice string, rows []frontpage.Decoration) string {
	characters := []rune(notice)
	marks := make([]noticeMark, len(characters))
	links, from := 0, 0
	for _, row := range rows {
		if !holds(notice, row) {
			continue
		}
		text := []rune(row.Text)
		for _, link := range row.Links {
			if link.Start < 0 || link.End > int64(len(text)) || link.Start >= link.End {
				continue
			}
			first, last, found := place(notice, string(text[link.Start:link.End]), from)
			if !found {
				continue
			}
			links, from = links+1, last
			for index := first; index < last; index++ {
				marks[index].href, marks[index].link = link.Href, links
			}
		}
		markFaces(notice, row.Runs, marks)
	}
	markAddresses(notice, marks, links)
	return writeNotice(characters, marks)
}

// place is the range of characters of notice that phrase fills, its spaces single, at or after the character from.
func place(notice, phrase string, from int) (first, last int, found bool) {
	words := strings.Join(strings.Fields(phrase), " ")
	start := len(string([]rune(notice)[:from]))
	at := strings.Index(notice[start:], words)
	if words == "" || at < 0 {
		return 0, 0, false
	}
	first = utf8.RuneCountInString(notice[:start+at])
	return first, first + utf8.RuneCountInString(words), true
}

// markFaces marks the italic and the bold runs of a decoration.
func markFaces(notice string, runs []frontpage.DecorationRun, marks []noticeMark) {
	from := 0
	for _, run := range runs {
		if run.Style == nil {
			continue
		}
		italic := stylemodel.Shapes[run.Style.Shape][0] != "" && stylemodel.Shapes[run.Style.Shape][0] != "normal"
		bold := stylemodel.Weights[run.Style.Series] >= 600
		first, last, found := place(notice, run.Text, from)
		if !found {
			continue
		}
		from = last
		for index := first; index < last; index++ {
			marks[index].italic, marks[index].bold = italic, bold
		}
	}
}

// markAddresses links each address the notice prints (a DOI, the journal's page) that lies in no recorded link.
func markAddresses(notice string, marks []noticeMark, links int) {
	for _, match := range namedPlace.FindAllStringSubmatchIndex(notice, -1) {
		start, resolver := match[0], ""
		if match[2] >= 0 {
			start, resolver = match[2], "https://doi.org/"
		}
		first := utf8.RuneCountInString(notice[:start])
		last := first + utf8.RuneCountInString(notice[start:match[1]])
		if slices.ContainsFunc(marks[first:last], func(mark noticeMark) bool { return mark.link > 0 }) {
			continue
		}
		links++
		for index := first; index < last; index++ {
			marks[index].href, marks[index].link = resolver+notice[start:match[1]], links
		}
	}
}

func writeNotice(characters []rune, marks []noticeMark) string {
	var html strings.Builder
	for first := 0; first < len(characters); {
		last := first + 1
		for last < len(characters) && marks[last].link == marks[first].link {
			last++
		}
		inner := writeFaces(characters[first:last], marks[first:last])
		if marks[first].link > 0 {
			inner = anchor(marks[first].href) + inner + "</a>"
		}
		html.WriteString(inner)
		first = last
	}
	return html.String()
}

func writeFaces(characters []rune, marks []noticeMark) string {
	var html strings.Builder
	for first := 0; first < len(characters); {
		last := first + 1
		for last < len(characters) && marks[last].italic == marks[first].italic && marks[last].bold == marks[first].bold {
			last++
		}
		inner := htmlkit.Escape(string(characters[first:last]))
		if marks[first].italic {
			inner = "<i>" + inner + "</i>"
		}
		if marks[first].bold {
			inner = "<b>" + inner + "</b>"
		}
		html.WriteString(inner)
		first = last
	}
	return html.String()
}

// withAddresses is a notice in HTML, each address it prints (a DOI, the journal's page) a link to it.
func withAddresses(notice string) string { return markNotice(notice, nil) }

// holds is whether a notice has the words of a decoration, as noticeTexts keeps them.
func holds(notice string, row frontpage.Decoration) bool {
	words := frontpage.NoticeForm(strings.Join(strings.Fields(row.Text), " "))
	return words != "" && strings.Contains(notice, words)
}

// printedFurniture is what the document keeps of the heads and feet of its pages, with its title and the names of its authors.
func (p *Paper) printedFurniture() (rows []frontpage.Decoration, names []string) {
	name, _ := p.doc.TitleFallback()
	names = []string{name}
	front, typed := p.doc.FrontmatterRecord()
	if !typed {
		if raw, stored := p.doc.Extra["page_decorations"]; stored {
			return frontpage.PreviewDecorationRecords(raw), names
		}
		return p.doc.PageDecorations, names
	}
	title, _ := front["title"].(string)
	names = append(names, title)
	authors, _ := front["authors"].([]any)
	for _, author := range authors {
		if entry, ok := author.(map[string]any); ok {
			name, _ := entry["name"].(string)
			names = append(names, name)
		}
	}
	return frontpage.PreviewDecorationRecords(front["decorations"]), names
}
