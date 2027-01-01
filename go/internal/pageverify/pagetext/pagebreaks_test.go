package pagetext

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// boxTree: table 1 with a first head (row 3: a caption; row 4: names), a head (rows 6 and 7), a foot (row 9), a body (row 11)
// and a scope inside the head.
const boxTree = `{"kind":"entity","type":"table","id":1,"parent":0,"scope_parent":0}
{"kind":"entity","type":"longtable_firsthead","id":2,"parent":1,"scope_parent":0}
{"kind":"entity","type":"row","id":3,"parent":1}
{"kind":"entity","type":"cell","id":30,"parent":3}
{"kind":"entity","type":"row","id":4,"parent":1}
{"kind":"entity","type":"cell","id":40,"parent":4}
{"kind":"entity","type":"cell","id":41,"parent":4}
{"kind":"entity","type":"longtable_head","id":5,"parent":1,"scope_parent":0}
{"kind":"entity","type":"group","id":50,"parent":1,"scope_parent":5}
{"kind":"entity","type":"row","id":6,"parent":1}
{"kind":"entity","type":"cell","id":60,"parent":6}
{"kind":"entity","type":"row","id":7,"parent":1}
{"kind":"entity","type":"cell","id":70,"parent":7}
{"kind":"entity","type":"cell","id":71,"parent":7}
{"kind":"entity","type":"longtable_foot","id":8,"parent":1,"scope_parent":0}
{"kind":"entity","type":"row","id":9,"parent":1}
{"kind":"entity","type":"cell","id":90,"parent":9}
{"kind":"entity","type":"longtable_body","id":10,"parent":1,"scope_parent":0}
{"kind":"entity","type":"row","id":11,"parent":1}
{"kind":"entity","type":"cell","id":110,"parent":11}
`

func TestWhatPageBreaksOfALongTablePrintIsOfThePages(t *testing.T) {
	const (
		text, caption, names, body = "1:0:0:0", "2:30:2:0", "3:40:2:0", "4:110:10:0"
		again, namesAgain, foot    = "5:60:5:0", "6:70:50:9", "7:90:8:0"
	)
	for name, item := range map[string]struct {
		pages    [][]string
		breaks   string
		formulas int
	}{
		"a first head and a head":     {[][]string{{text, caption, names, body, foot}, {again, namesAgain, body}}, "1/7 2/5 2/6", 1},
		"a first head of the caption": {[][]string{{caption, body}, {namesAgain, body}, {namesAgain, body}}, "3/6", 1},
		"one head on every page":      {[][]string{{namesAgain, body, foot}, {namesAgain, body, foot}}, "1/7 2/6", 1},
		"no long table":               {[][]string{{text}}, "", 0},
	} {
		records := strings.Builder{}
		for index, glyphs := range item.pages {
			columns := [4][]string{}
			for _, glyph := range glyphs {
				for column, number := range strings.Split(glyph, ":") {
					columns[column] = append(columns[column], number)
				}
			}
			list := func(column int) string { return "[" + strings.Join(columns[column], ",") + "]" }
			_, _ = fmt.Fprintf(&records, `{"page":%d,"glyphs":{"owner":%s,"slot":%s,"box_entity":%s,"scope_entity":%s,"formula":%s}}`, index+1, list(0), list(3), list(1), list(2), list(3))
		}
		found, err := ReadPageBreaks(strings.NewReader(boxTree), strings.NewReader(records.String()))
		if err != nil {
			t.Fatal(err)
		}
		places := []string{}
		for at := range found.Glyphs {
			places = append(places, fmt.Sprintf("%d/%d", at.Page, at.Owner))
		}
		slices.Sort(places)
		if got := strings.Join(places, " "); got != item.breaks || len(found.Formulas) != item.formulas {
			t.Errorf("%s: %s, formulas %v", name, got, found.Formulas)
		}
	}
}
