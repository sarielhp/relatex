package nativetrace

import (
	"github.com/sarielhp/relatex/internal/stagefail"
	"testing"
)

// The expectations are Ruby's Kernel#Float.
func TestFloatIsRubysKernelFloat(t *testing.T) {
	cases := []struct {
		text string
		want float64
	}{{"1", 1}, {" 2.5 ", 2.5}, {"-.5", -0.5}, {"1e3", 1000}, {"+4", 4}}
	for _, c := range cases {
		if got := Float(c.text); got != c.want {
			t.Errorf("Float(%q) = %v, want %v", c.text, got, c.want)
		}
	}
	for _, text := range []string{"abc", "1.5.2", "inf", "nan", ""} {
		func() {
			defer func() {
				if _, ok := recover().(stagefail.ArgumentError); !ok {
					t.Errorf("Float(%q) did not raise an ArgumentError", text)
				}
			}()
			Float(text)
		}()
	}
}

func TestParseKeepsElementsInOrder(t *testing.T) {
	document := Parse([]byte(`<document><page n="1"><line><char c="a"/></line></page><page n="2"/></document>`))
	pages := document.Descendants("page")
	if len(pages) != 2 || pages[0].Attrs["n"] != "1" || len(pages[0].Descendants("char")) != 1 || pages[0].Parent.Name != "document" {
		t.Fatalf("unexpected tree: %+v", pages)
	}
}
