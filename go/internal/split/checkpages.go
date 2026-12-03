package split

import (
	"fmt"
	"strings"

	"github.com/sarielhp/relatex/internal/pagetree"
)

// CheckPage is one page the browser checks of a split book load in place of the whole page: the
// page as it stands with its main element holding one part of the page's main.
type CheckPage struct {
	Name string
	HTML string
}

// The names of the check pages: the frame (the page with an empty main), each unit's, the notes'.
const (
	FrameName = "relatex-check-frame.html"
	NotesName = "relatex-check-notes.html"
	unitStem  = "relatex-check-"
)

// CheckPages are the pages the browser checks of a split book load one at a time instead of the
// whole page (which is too large for one browser tab): the frame first, the page with its main
// element emptied, then one page per unit, the page with its main holding what the unit's file
// holds of main (as Check reads it: navigation and previews left out, links read as the page's,
// headings at the page's levels) up to the document element, and last the notes that follow the
// document element, when there are any. The split must be faithful (Check), so the units' parts
// and the notes, joined in order with each continued copy merged into the element it continues,
// are the page's main: a page's inventory read in this order is the whole page's.
func CheckPages(page string, files []File) ([]CheckPage, error) {
	whole, mains, err := verified(page, files)
	if err != nil {
		return nil, err
	}
	pages := []CheckPage{{Name: FrameName, HTML: withMain(whole, nil)}}
	var notes []*pagetree.Node
	for index, main := range mains {
		at := documentIndex(main)
		if at < 0 {
			return nil, fmt.Errorf("%s: the main element holds no document element", files[index+1].Name)
		}
		pages = append(pages, CheckPage{Name: unitStem + files[index+1].Name, HTML: withMain(whole, main.Children[:at+1])})
		notes = append(notes, main.Children[at+1:]...)
	}
	if hasElement(notes) {
		pages = append(pages, CheckPage{Name: NotesName, HTML: withMain(whole, notes)})
	}
	return pages, nil
}

// documentIndex is the index of main's document element (data-structure="document", the page's
// or its continued copy), or -1.
func documentIndex(main *pagetree.Node) int {
	for index, child := range main.Children {
		if structure, _ := child.Attr("data-structure"); structure == "document" {
			return index
		}
	}
	return -1
}

func hasElement(nodes []*pagetree.Node) bool {
	for _, n := range nodes {
		if n.Name != "" {
			return true
		}
	}
	return false
}

// withMain is the page written as HTML with children as its main element's.
func withMain(whole *checkedPage, children []*pagetree.Node) string {
	saved := whole.main.Children
	whole.main.Children = children
	defer func() { whole.main.Children = saved }()
	var builder strings.Builder
	builder.WriteString("<!DOCTYPE html>\n")
	pagetree.WriteHTML(&builder, whole.html)
	builder.WriteString("\n")
	return builder.String()
}
