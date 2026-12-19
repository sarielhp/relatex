package typstfloats

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
)

// The caption-head switch: a caption's printed head is its Typst head where the text opens with it (after a drawn
// rule, papers4/1021; "Figure 1.1" whole; a head without a separator); a head observed empty is none; the derived head
// stands where it ends with the printed one, where the text does not open with it and without printed_head.
func TestFloatCaptionHead(t *testing.T) {
	for _, test := range []struct {
		name    string
		printed any
		text    string
		want    []string // supplement, number, separator, caption text
	}{
		{"same head", "Figure 3", "Figure 3: Results", []string{"Figure", "3", ":", "Results"}},
		{"legacy", nil, "Figure 3: Results", []string{"Figure", "3", ":", "Results"}},
		{"rule before", "Figure 1", markup.Marker + "Figure 1 Caption text", []string{"Figure", "1", "", "Caption text"}},
		{"legacy misses the rule", nil, markup.Marker + "Figure 1 Caption text", nil},
		{"an image before is no rule", "Figure 1", markup.Marker + "Figure 1 Caption text", nil},
		{"printed is shorter", "Fig. 2", "Fig. 2.Results.", []string{"Fig.", "2", ".", "Results."}},
		{"no space in the head", "Fig.1", "Fig.1. Results.", []string{"Fig.", "1", ".", "Results."}},
		{"no space, colon", "Fig.4", "Fig.4: Results", []string{"Fig.", "4", ":", "Results"}},
		{"thin space in head", "Fig.1", "Fig.\u20091: Results", []string{"Fig.", "1", ":", "Results"}},
		{"nbsp in head", "Fig.2", "Fig.\u00A02. Results.", []string{"Fig.", "2", ".", "Results."}},
		{"mixed unicode spaces in head", "Fig.3", "Fig. \u20093: Results", []string{"Fig.", "3", ":", "Results"}},
		{"trailing space only", "Fig.\u2009", "Fig.\u2009 Results", nil},
		{"observed empty", "", "Figure 3: Results", nil},
		{"text opens otherwise", "Figure 4", "Figure 3: Results", []string{"Figure", "3", ":", "Results"}},
		{"sub-label", "(a)", "(a) Left", nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			caption := map[string]any{"type": "float_caption"}
			if test.printed != nil {
				caption["semantics"] = map[string]any{"kind": "caption", "printed_head": test.printed}
			}
			textNode := map[string]any{"type": "paragraph", "content": []any{map[string]any{"type": "text", "text": test.text}}}
			if rest, marked := strings.CutPrefix(test.text, markup.Marker); marked {
				// A leading mark is 113m's drawn rule, or an image where the case says so.
				lead := map[string]any{"type": "rule", "width_sp": int64(473625), "height_sp": int64(473625), "depth_sp": int64(0)}
				if strings.Contains(test.name, "image") {
					lead = map[string]any{"type": "image"}
				}
				textNode["content"] = []any{lead, map[string]any{"type": "text", "text": rest}}
			}
			match := floatCaptionHead(paperdoc.NodeFromMap(caption), paperdoc.NodeFromMap(textNode), test.text)
			var got []string
			if match != nil {
				got = []string{test.text[match[2]:match[3]], test.text[match[4]:match[5]], test.text[match[6]:match[7]],
					test.text[match[1]:]}
				for _, part := range got {
					if !utf8.ValidString(part) {
						t.Errorf("invalid UTF-8 in caption head part %q", part)
					}
				}
			}
			if len(got) != len(test.want) || (got != nil && (got[0] != test.want[0] || got[1] != test.want[1] ||
				got[2] != test.want[2] || got[3] != test.want[3])) {
				t.Errorf("head %q, want %q", got, test.want)
			}
		})
	}
}
