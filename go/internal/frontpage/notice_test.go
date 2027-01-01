// suite: unit
package frontpage

import (
	"reflect"
	"testing"
)

const licenceAddress = "https://creativecommons.org/licenses/by/4.0"

func TestTheLinksOfADecorationAreRangesOfItsText(t *testing.T) {
	records := []map[string]any{
		{"kind": "external_link", "type": "definition", "link": int64(2), "href": licenceAddress, "seq": int64(1), "source": "hyperref-execution"},
		{"kind": "external_link", "type": "definition", "link": int64(3), "href": "mailto:a@b.org", "seq": int64(2), "source": "hyperref-execution"},
		{"kind": "flow_candidate", "owner": int64(7), "items": []any{
			map[string]any{"type": "image", "external_link": int64(2)}, map[string]any{"type": "text", "external_link": int64(2)},
			map[string]any{"type": "text", "external_link": int64(2)}, map[string]any{"type": "text"},
			map[string]any{"type": "text", "external_link": int64(3)}}},
	}
	evidence, err := DecodeDecorationEvidence(records)
	if err != nil {
		t.Fatal(err)
	}
	glyphs := []DecorationGlyph{{Text: "a", Owner: 7, Slot: 2}, {Text: "b", Owner: 7, Slot: 3}, {Text: "c", Owner: 7, Slot: 4},
		{Text: "d", Owner: 7, Slot: 5}}
	want := []DecorationLink{{Start: 0, End: 3, Href: licenceAddress}}
	if got := decorationLinks("a b c d", glyphs, evidence.items); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
}

func TestADecorationKeepsOnlyExactLinksAndPictures(t *testing.T) {
	picture := DecorationImage{Asset: "0000000000000000000000000000000000000000000000000000000000000000", Alt: "x",
		Href: licenceAddress, WidthSP: 5, HeightSP: 5}
	row := Decoration{Text: "words", Links: []DecorationLink{{Start: 0, End: 5, Href: licenceAddress}}, Images: []DecorationImage{picture}}
	if err := validateNoticeMedia(row); err != nil {
		t.Fatal(err)
	}
	for _, link := range []DecorationLink{{Start: 0, End: 6, Href: licenceAddress}, {Start: 2, End: 2, Href: licenceAddress},
		{Start: 0, End: 2, Href: "javascript:x"}, {Start: 0, End: 2, Href: "https://u@b.org/"}} {
		if validateNoticeMedia(Decoration{Text: "words", Links: []DecorationLink{link}}) == nil {
			t.Errorf("%v passed", link)
		}
	}
	for _, change := range []func(*DecorationImage){func(i *DecorationImage) { i.Asset = "x" }, func(i *DecorationImage) { i.WidthSP = 0 },
		func(i *DecorationImage) { i.Href = "file:///x" }, func(i *DecorationImage) { i.Alt = "" }, func(i *DecorationImage) { i.Source = "../x" }} {
		wrong := picture
		change(&wrong)
		if validateNoticeMedia(Decoration{Text: "words", Images: []DecorationImage{wrong}}) == nil {
			t.Errorf("%v passed", wrong)
		}
	}
	stored := decodeDecorationRecords([]any{decorationToMap(row)}, true)
	if !reflect.DeepEqual(stored[0].Links, row.Links) || !reflect.DeepEqual(stored[0].Images, row.Images) || stored[0].Invalid {
		t.Errorf("got %+v", stored[0])
	}
	extra := decorationImageMap(picture)
	extra["more"] = int64(1)
	if !decodeDecorationImage(extra, true).Invalid {
		t.Error("an unknown field passed")
	}
}
