package accessibility

import (
	"fmt"
	"strings"

	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// shownWords is how many words of a picture's text its message quotes.
const shownWords = 8

// originalText is the first words of a figure's PDF original; "" when it holds no word of three or
// more letters or cannot be read.
func originalText(htmlRoot, relative string) string {
	text, read := readOriginal(htmlRoot, relative)
	if !read || !word.Match(text) {
		return ""
	}
	fields := strings.Fields(string(text))
	return strings.Join(fields[:min(len(fields), shownWords)], " ")
}

// describeTextImages gives each images_of_text item its message: where the picture stands, what it is
// (a drawing of the source, or a picture file the author supplied) and what its description is to do.
func describeTextImages(items []Item, images []placedSpan, first func(*paperdoc.Span) string) {
	spans := map[string]*paperdoc.Span{}
	for _, image := range images {
		if image.span.ID != nil {
			spans[*image.span.ID] = image.span
		}
	}
	for index := range items {
		if id := items[index].ID; id != nil && spans[*id] != nil {
			items[index].Text = textImageMessage(items[index].ImageKind, spans[*id], quoted(first, spans[*id]))
		}
	}
}

// quoted is first(span), or "" when the figure cannot be identified (countedWords).
func quoted(first func(*paperdoc.Span) string, span *paperdoc.Span) (words string) {
	defer func() {
		if recover() != nil {
			words = ""
		}
	}()
	return first(span)
}

func textImageMessage(kind string, span *paperdoc.Span, words string) string {
	where := ""
	if file := spanText(span.SourceFile); file != "" && span.SourceLine != nil {
		where = fmt.Sprintf("%s:%d: ", strings.TrimPrefix(file, "./"), *span.SourceLine)
	}
	source := spanText(span.Source)
	switch {
	case !strings.HasPrefix(source, htmlkit.PictureSource) && kind == "table":
		return where + source + " is a table you supplied as a picture file: set it as a tabular, or give its contents in the description"
	case !strings.HasPrefix(source, htmlkit.PictureSource):
		return where + source + " is a picture file you supplied: its description should carry what it says"
	case words == "":
		return where + "this picture is a drawing: its description should say what it shows"
	}
	return where + fmt.Sprintf("this picture contains text (first words: %q); its description should carry it", words)
}
