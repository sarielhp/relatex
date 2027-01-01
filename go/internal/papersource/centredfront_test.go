// suite: unit
package papersource

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

func TestLinesOnTheMiddle(t *testing.T) {
	for name, test := range map[string]struct {
		lines []reading.Extent
		want  bool
	}{
		"an author":                    {[]reading.Extent{{Left: 281, Right: 335}}, true},
		"an affiliation of two lines":  {[]reading.Extent{{Left: 183, Right: 433}, {Left: 194, Right: 422}}, true},
		"a long list of authors":       {[]reading.Extent{{Left: 56, Right: 560}, {Left: 61, Right: 555}, {Left: 200, Right: 416}}, true},
		"one full line":                {[]reading.Extent{{Left: 109, Right: 507}}, false},
		"a full paragraph, last short": {[]reading.Extent{{Left: 109, Right: 507}, {Left: 109, Right: 202}}, false},
		"full lines":                   {[]reading.Extent{{Left: 109, Right: 507}, {Left: 109, Right: 507}}, false},
		"authors a space off":          {[]reading.Extent{{Left: 148.7, Right: 470.5}, {Left: 211.9, Right: 411.1}}, true},
		"an indent of the last line":   {[]reading.Extent{{Left: 109, Right: 507}, {Left: 119, Right: 503}}, false},
		"two lines as long":            {[]reading.Extent{{Left: 187.5, Right: 428.8}, {Left: 186.5, Right: 429.7}}, true},
		"a line at the left":           {[]reading.Extent{{Left: 109, Right: 240}}, false},
		"the first line has an indent": {[]reading.Extent{{Left: 119, Right: 507}, {Left: 109, Right: 507}}, false},
	} {
		if got := allOnMiddle(test.lines, 308, 508); got != test.want {
			t.Errorf("%s: %v, want %v", name, got, test.want)
		}
	}
}

// The affiliation under a centred title is centred with it and its first line ends where it was told to; the abstract below it stays.
func TestCentreUnderTitle(t *testing.T) {
	paragraph := func(id, text string) *paperdoc.Node {
		return &paperdoc.Node{ID: id, Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: &text}}}
	}
	said := func(words string) *wordsOfLine {
		line := &wordsOfLine{}
		line.text.WriteString(words)
		line.firstWord = 230
		return line
	}
	centred, width := reading.Centred, int64(33415168) // 508 bp
	document := &paperdoc.Document{Root: "d", PageGeometry: &paperdoc.PageGeometry{TextWidthSP: &width}, Nodes: map[string]*paperdoc.Node{
		"d":     {ID: "d", Type: "document", Children: []string{"title", "place", "abstract", "short"}},
		"title": paragraph("title", "Events"), "place": paragraph("place", "Rio Brasil"),
		"abstract": paragraph("abstract", "We study"), "short": paragraph("short", "Rio")}}
	document.Nodes["title"].Align = &centred
	reader := &lineReader{lines: map[string][]reading.Extent{"title": {{Left: 228, Right: 388}}, "place": {{Left: 183, Right: 433}, {Left: 194, Right: 422}},
		"abstract": {{Left: 109, Right: 507}, {Left: 109, Right: 200}}, "short": {{Left: 281, Right: 335}}},
		texts: map[string][]*wordsOfLine{"place": {said("Rio"), said("Brasil")}}}
	reader.centreUnderTitle(document)
	if place := document.Nodes["place"]; place.Align == nil || *place.Align != reading.Centred || len(place.Content) != 3 || !place.Content[1].LineBreak {
		t.Errorf("affiliation %+v", place)
	}
	if document.Nodes["abstract"].Align != nil || document.Nodes["short"].Align != nil {
		t.Error("what stands below the block is centred too")
	}
}

// A line as wide as the abstract is centred between two centred ones, also where TeX's own skips centre the one below it (papers/0226).
func TestAFullLineBetweenCentredOnes(t *testing.T) {
	for name, test := range map[string]struct {
		below reading.Extent
		want  bool
	}{"an author below": {reading.Extent{Left: 270, Right: 346}, true}, "a line at another place": {reading.Extent{Left: 109, Right: 185}, false}} {
		centred, width := reading.Centred, int64(33415168) // 508 bp
		document := &paperdoc.Document{Root: "d", PageGeometry: &paperdoc.PageGeometry{TextWidthSP: &width}, Nodes: map[string]*paperdoc.Node{
			"d":      {ID: "d", Type: "document", Children: []string{"author", "place", "below"}},
			"author": {ID: "author", Type: "paragraph", Align: &centred}, "place": {ID: "place", Type: "paragraph"},
			"below": {ID: "below", Type: "paragraph", Align: &centred}}}
		reader := &lineReader{lines: map[string][]reading.Extent{"author": {{Left: 228, Right: 388}}, "place": {{Left: 109, Right: 507}},
			"below": {test.below}, "abstract": {{Left: 109, Right: 507}, {Left: 109, Right: 200}}}}
		reader.centreUnderTitle(document)
		if got := document.Nodes["place"].Align != nil; got != test.want {
			t.Errorf("%s: centred %v, want %v", name, got, test.want)
		}
	}
}

// One long line in the middle is an affiliation unless a paragraph of several lines has the same measure.
func TestALongLineOnTheMiddle(t *testing.T) {
	for name, test := range map[string]struct {
		line, other reading.Extent
		want        bool
	}{
		"an affiliation":           {reading.Extent{Left: 100, Right: 516}, reading.Extent{Left: 109, Right: 507}, true},
		"a line of an abstract":    {reading.Extent{Left: 109, Right: 507}, reading.Extent{Left: 109, Right: 507}, false},
		"a line of the text":       {reading.Extent{Left: 54, Right: 562}, reading.Extent{Left: 54, Right: 562}, false},
		"as long as both columns":  {reading.Extent{Left: 54, Right: 562}, reading.Extent{Left: 54, Right: 299}, true},
		"as long as the title":     {reading.Extent{Left: 95, Right: 521}, reading.Extent{Left: 109, Right: 507}, true},
		"a line not on the middle": {reading.Extent{Left: 54, Right: 516}, reading.Extent{Left: 109, Right: 507}, false},
	} {
		reader := &lineReader{lines: map[string][]reading.Extent{"line": {test.line}, "title": {{Left: 95, Right: 521}}, "other": {test.other, {Left: 109, Right: 200}},
			"caption": {{Left: 100, Right: 516}, {Left: 200, Right: 416}}}}
		if got := reader.longLine("line", 308); got != test.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

// An affiliation as wide as the lines of the abstract is one of the block when a centred one follows it (papers3/0786); the only line of a
// text below the block is not.
func TestALineAsWideAsTheAbstract(t *testing.T) {
	paragraph := func(id string) *paperdoc.Node {
		return &paperdoc.Node{ID: id, Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: &id}}}
	}
	centred, width := reading.Centred, int64(33415168)
	document := &paperdoc.Document{Root: "d", PageGeometry: &paperdoc.PageGeometry{TextWidthSP: &width}, Nodes: map[string]*paperdoc.Node{
		"d":     {ID: "d", Type: "document", Children: []string{"title", "rome", "leeds", "line", "abstract"}},
		"title": paragraph("title"), "rome": paragraph("rome"), "leeds": paragraph("leeds"), "line": paragraph("line"), "abstract": paragraph("abstract")}}
	document.Nodes["title"].Align = &centred
	full := reading.Extent{Left: 109, Right: 507}
	reader := &lineReader{lines: map[string][]reading.Extent{"title": {{Left: 228, Right: 388}}, "rome": {full}, "leeds": {{Left: 281, Right: 335}},
		"line": {full}, "abstract": {full, full, {Left: 109, Right: 200}}}}
	reader.centreUnderTitle(document)
	for id, want := range map[string]bool{"rome": true, "leeds": true, "line": false, "abstract": false} {
		if got := document.Nodes[id].Align != nil; got != want {
			t.Errorf("%s centred: %v, want %v", id, got, want)
		}
	}
}

// A line that a space at its end moves off the middle is centred between two centred paragraphs, and stays when none follows it.
func TestCentreStrayLineBetween(t *testing.T) {
	for _, test := range []struct {
		name, last string
		place      reading.Extent
		want       bool
	}{
		{"between two", reading.Centred, reading.Extent{Left: 129, Right: 483}, true},
		{"nothing centred after it", "", reading.Extent{Left: 129, Right: 483}, false},
		{"too far off", reading.Centred, reading.Extent{Left: 109, Right: 490}, false},
	} {
		centred, width, text := reading.Centred, int64(33415168), "Rio" // 508 bp
		node := func(id string) *paperdoc.Node {
			return &paperdoc.Node{ID: id, Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: &text}}}
		}
		document := &paperdoc.Document{Root: "d", PageGeometry: &paperdoc.PageGeometry{TextWidthSP: &width}, Nodes: map[string]*paperdoc.Node{
			"d":      {ID: "d", Type: "document", Children: []string{"author", "place", "date"}},
			"author": node("author"), "place": node("place"), "date": node("date")}}
		document.Nodes["author"].Align = &centred
		date := reading.Extent{Left: 109, Right: 240}
		if test.last != "" {
			document.Nodes["date"].Align, date = &centred, reading.Extent{Left: 251, Right: 365}
		}
		reader := &lineReader{lines: map[string][]reading.Extent{"author": {{Left: 265, Right: 351}}, "place": {test.place}, "date": {date}}}
		reader.centreUnderTitle(document)
		if got := document.Nodes["place"].Align != nil; got != test.want {
			t.Errorf("%s: centred %v", test.name, got)
		}
	}
}
