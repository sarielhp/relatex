package html

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// Two pictures beside each other, each with a description, and a caption: each description stands under its picture, the caption last.
func TestDescriptionsStandUnderTheirPictures(t *testing.T) {
	t.Parallel()
	long, kind := "A line rises.", "image"
	picture := func(described bool) *paperdoc.Node {
		span := &paperdoc.Span{Type: kind}
		if described {
			span.LongDescription = &long
		}
		return &paperdoc.Node{Type: "paragraph", Content: []*paperdoc.Span{span}}
	}
	float := &paperdoc.Node{Children: []string{"a", "b", "both", "caption"}}
	places := func() map[string]string {
		return map[string]string{"a": "grid-column:2 / span 1;grid-row:1;justify-self:center", "b": "grid-column:3 / span 1;grid-row:1;justify-self:center",
			"both": "grid-row:2;display:grid", "caption": "grid-row:3"}
	}
	both := picture(true)
	both.Content = append(both.Content, both.Content[0])
	nodes := map[string]*paperdoc.Node{"a": picture(true), "b": picture(true), "both": both, "caption": {Type: "float_caption"}}
	grid := figureGrid{style: "display:grid", children: places()}
	grid.describedPlaces(float, nodes)
	for child, want := range map[string]string{
		"a":       "grid-column:2 / span 1;grid-row:1;justify-self:center|grid-column:2 / span 1;grid-row:2;justify-self:center;--open-row:3",
		"b":       "grid-column:3 / span 1;grid-row:1;justify-self:center|grid-column:3 / span 1;grid-row:2;justify-self:center;--open-row:4",
		"both":    "grid-row:7;display:grid|grid-row:11;--open-row:11|grid-row:12;--open-row:12",
		"caption": "grid-row:13",
	} {
		if grid.children[child] != want {
			t.Errorf("%s: %s, want %s", child, grid.children[child], want)
		}
	}
	plain := figureGrid{style: "display:grid", children: places()}
	plain.describedPlaces(float, map[string]*paperdoc.Node{"a": picture(false), "b": picture(false)})
	if plain.children["caption"] != "grid-row:3" {
		t.Errorf("a grid without descriptions changed: %v", plain.children)
	}
}

func TestADescriptionGetsItsPlace(t *testing.T) {
	t.Parallel()
	got := placedInGrid(`<p id="a"><img></p><details id="d" class="long-description"><p>A line.</p></details>`, "grid-row:1|grid-row:2;--open-row:3")
	want := `<p id="a" style="grid-row:1"><img></p><details style="grid-row:2;--open-row:3" id="d" class="long-description"><p>A line.</p></details>`
	if got != want {
		t.Errorf("got %s", got)
	}
	if got := placedInGrid(`<p id="a"><img></p>`, "grid-row:1|grid-row:2"); strings.Contains(got, "|") {
		t.Errorf("no description: %s", got)
	}
}

func TestDescriptionsAreNumberedThroughTheFigure(t *testing.T) {
	one := func(label string) string {
		return `<details data-kind="long-description"><summary>` + label + `</summary><p>A.</p></details>`
	}
	content := one("Description of the figure (1 of 2)") + one("Description of the figure (2 of 2)") + "<p></p>" +
		`<details data-kind="long-description"><summary>Description of the figure</summary><details><summary>More about this figure</summary></details></details>`
	want := one("Description of the figure (1 of 3)") + one("Description of the figure (2 of 3)") + "<p></p>" +
		`<details data-kind="long-description"><summary>Description of the figure (3 of 3)</summary><details><summary>More about this figure (3 of 3)</summary></details></details>`
	if got := numberDescriptions(content); got != want {
		t.Errorf("got %s", got)
	}
	for _, kept := range []string{one("Description of the figure"), "<figure ><p></p></figure>" + one("Description of the figure (1 of 2)") + one("Description of the figure (2 of 2)")} {
		if got := numberDescriptions(kept); got != kept {
			t.Errorf("changed: %s", got)
		}
	}
}
