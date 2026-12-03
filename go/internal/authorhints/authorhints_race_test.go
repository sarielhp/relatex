package authorhints

import (
	"sync"
	"testing"
)

func TestConcurrentHintCommentAndJSONParsing(t *testing.T) {
	contract := contract(t)
	sources := []Source{{Path: "main.tex", Text: "%% relatex speech: \\Im = \"image\"\n" +
		"%% relatex alt: fig:a = \"a disk\"\n"}}
	data := []byte(`{"speech":{"Im":"the image"},"tables":{"tab:a":{"header_rows":1}},` +
		`"colour_captions":{"fig:c":"cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"}}`)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 50 {
				hints, err := Parse(sources, data, contract)
				if err != nil {
					t.Errorf("Parse: %v", err)
					return
				}
				if hint, ok := hints.Get("speech", "Im"); !ok || hint.Value != "the image" || hint.File != FileName {
					t.Errorf("speech Im = %+v, %v", hint, ok)
					return
				}
				if hint, ok := hints.Get("alt", "fig:a"); !ok || hint.Value != "a disk" || hint.File != "main.tex" {
					t.Errorf("alt fig:a = %+v, %v", hint, ok)
					return
				}
				table, ok := hints.Table("tab:a")
				if !ok || table.Rows == nil || *table.Rows != 1 || table.Columns != nil {
					t.Errorf("table tab:a = %+v, %v", table, ok)
					return
				}
				if hint, ok := hints.Get(ColourCaptionsSection, "fig:c"); !ok || len(hint.Value) != 64 {
					t.Errorf("colour caption = %+v, %v", hint, ok)
					return
				}
				if len(hints.Conflicts) != 1 || hints.Conflicts[0].Winner.Value != "the image" {
					t.Errorf("conflicts = %+v", hints.Conflicts)
					return
				}
				if len(hints.Unknown) != 0 {
					t.Errorf("unknown sections = %+v", hints.Unknown)
					return
				}
			}
		})
	}
	wg.Wait()
}

func TestMalformedHintsAndUnknownSections(t *testing.T) {
	contract := contract(t)
	const sum = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	for _, bad := range []string{
		`{not json`,
		`[]`,
		`{"speech":"image"}`,
		`{"sound":{"Im":"image"}}`,
		`{"speech":{"Im":3}}`,
		`{"tables":{"tab:a":{"header_rows":"1"}}}`,
		`{"tables":{"tab:a":{"header_rows":-1}}}`,
		`{"colour_captions":{"fig:a":{"sha256":"not-a-sha","kind":"author"}}}`,
		`{"colour_captions":{"fig:a":{"sha256":"` + sum + `","kind":"sampled"}}}`,
	} {
		if _, err := Parse(nil, []byte(bad), contract); err == nil {
			t.Errorf("accepted malformed hints %s", bad)
		}
	}
	for _, text := range []string{"%% relatex sound: \\Im = \"image\"\n", "%% relatex color_captions: fig:a = \"" + sum + "\"\n"} {
		hints, err := Parse([]Source{{Path: "main.tex", Text: text}}, nil, contract)
		if err != nil {
			t.Fatal(err)
		}
		if len(hints.Unknown) != 1 {
			t.Errorf("%q: unknown sections = %+v", text, hints.Unknown)
		}
	}
	for _, bad := range []string{"", "header_rows", "header_rows=-1", "rows=1", "header_rows=1 header_rows=x"} {
		if _, err := ParseTableHint(bad); err == nil {
			t.Errorf("accepted table hint %q", bad)
		}
	}
}

// The hints file spells the colour section in British English (decision 188): the British key is
// read, and the American spelling is an unknown section a comment records or the schema refuses.
func TestColourSectionSpelling(t *testing.T) {
	contract := contract(t)
	const sum = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	british, err := Parse(nil, []byte(`{"colour_captions":{"fig:a":"`+sum+`"}}`), contract)
	if err != nil {
		t.Fatal(err)
	}
	if hint, ok := british.Get(ColourCaptionsSection, "fig:a"); !ok || hint.Value != sum {
		t.Errorf("British section = %+v, %v", hint, ok)
	}
	if _, americanErr := Parse(nil, []byte(`{"color_captions":{"fig:a":"`+sum+`"}}`), contract); americanErr == nil {
		t.Error("the American section name was accepted in hints.json")
	}
	comment, err := Parse([]Source{{Path: "main.tex", Text: "%% relatex color_captions: fig:a = \"" + sum + "\"\n"}}, nil, contract)
	if err != nil {
		t.Fatal(err)
	}
	if len(comment.Unknown) != 1 || comment.Unknown[0].Section != "color_captions" {
		t.Errorf("an American-spelled comment section = %+v", comment.Unknown)
	}
}
