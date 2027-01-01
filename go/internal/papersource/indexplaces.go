package papersource

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/bookindex"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// indexPlace is a place the index graph names by its block and its span there: an anchor in the text, or a page number of an entry (then with
// the letters it is counted in). The graph is made with the document; the passes behind it trim the texts and add spans.
type indexPlace struct {
	content     []*paperdoc.Span // of the block, as it was
	block       *string
	span, start *int64
	text        string
}

// indexPlaces are the places of the index of a document as it stands now.
func indexPlaces(document *paperdoc.Document) []indexPlace {
	graph := document.Index
	if graph == nil {
		return nil
	}
	places := []indexPlace{}
	for at := range graph.Anchors {
		anchor := &graph.Anchors[at]
		places = appendPlace(places, document, &anchor.Block, &anchor.Span, nil)
	}
	for _, index := range graph.Indexes {
		for _, entry := range index.Entries {
			places = locatorPlaces(places, document, entry.Locators)
		}
	}
	return places
}

func locatorPlaces(places []indexPlace, document *paperdoc.Document, locators []bookindex.PlacedLocator) []indexPlace {
	for at := range locators {
		if locator := &locators[at]; locator.Placed {
			places = appendPlace(places, document, &locator.Block, &locator.Span, &locator.Start)
		}
	}
	return places
}

func appendPlace(places []indexPlace, document *paperdoc.Document, block *string, span, start *int64) []indexPlace {
	node := document.Nodes[*block]
	if node == nil || *span < 0 || *span >= int64(len(node.Content)) {
		return places
	}
	place := indexPlace{content: slices.Clip(node.Content), block: block, span: span, start: start}
	if text := node.Content[*span].Text; text != nil {
		place.text = *text
	}
	return append(places, place)
}

// followSpans gives the places the blocks and the numbers their spans have now. A span that was replaced is looked for behind the last one
// before it that is left; a place whose block is gone with all that stood before it stays, and the check of the document refuses it.
func followSpans(document *paperdoc.Document, places []indexPlace) {
	if len(places) == 0 {
		return
	}
	type seat struct {
		block string
		at    int
	}
	seats := map[*paperdoc.Span]seat{}
	for id, node := range document.Nodes {
		for at, span := range node.Content {
			seats[span] = seat{id, at}
		}
	}
	for _, place := range places {
		held := int(*place.span)
		for at := held; at >= 0; at-- {
			now, kept := seats[place.content[at]]
			if !kept {
				continue
			}
			*place.block, *place.span = now.block, int64(min(now.at+held-at, len(document.Nodes[now.block].Content)-1))
			break
		}
		node := document.Nodes[*place.block]
		if place.start == nil || node == nil || *place.span >= int64(len(node.Content)) {
			continue
		}
		if text := node.Content[*place.span].Text; text != nil {
			*place.start -= int64(trimmedLetters(place.text, *text))
		}
	}
}

// trimmedLetters is how many spaces a text lost at its start.
func trimmedLetters(before, now string) int {
	for lost := 0; ; lost++ {
		switch rest := before[lost:]; {
		case strings.HasPrefix(now, rest):
			return lost
		case !strings.HasPrefix(rest, " "):
			return 0
		}
	}
}
