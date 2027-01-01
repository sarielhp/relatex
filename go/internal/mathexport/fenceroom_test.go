package mathexport

// suite: unit

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
)

// The width is that of the size of the page's font which has the printed height; a sign the font does not stretch keeps its own.
func TestADelimiterHasTheWidthOfItsSize(t *testing.T) {
	for _, delimiter := range []struct{ sign, attributes, want string }{
		{"(", `data-relatex-height="1.200"`, "width:0.458em"}, {"(", `data-relatex-height="2.4"`, "width:0.736em"},
		{")", `data-relatex-height="9"`, "width:0.875em"}, {"[", `data-relatex-height="1"`, ""},
		{"/", `data-relatex-height="2.4"`, "width:1.222em"}, {"↑", `data-relatex-height="2.4"`, ""},
		{"(", `data-relatex-height="2.4" stretchy="false"`, ""}, {"(", "", ""},
	} {
		root := ParseRaw(`<math xmlns="http://www.w3.org/1998/Math/MathML"><mo ` + delimiter.attributes + `>` + delimiter.sign + `</mo></math>`)
		node := root.Elements()[0]
		fenceRoom(node)
		if got := node.Get("style"); got != delimiter.want || node.Get(fenceHeight) != "" {
			t.Errorf("%v: %q", delimiter, got)
		}
	}
}

// The checks have the same table (lib/relatex/math_fence_room.rb).
func TestTheChecksHaveTheSameSizes(t *testing.T) {
	ruby, err := os.ReadFile("../../../lib/relatex/math_fence_room.rb")
	if err != nil {
		t.Skip("no Ruby tree")
	}
	for _, font := range fenceSizes {
		for _, size := range font.sizes {
			if pair := fmt.Sprintf("[%s, %s]", rubyNumber(size[0]), rubyNumber(size[1])); !strings.Contains(string(ruby), pair) {
				t.Errorf("%s: %s is not in the table of the checks", font.signs, pair)
			}
		}
	}
}

func rubyNumber(value float64) string {
	text := strconv.FormatFloat(value, 'f', -1, 64)
	if !strings.Contains(text, ".") {
		text += ".0"
	}
	return text
}
