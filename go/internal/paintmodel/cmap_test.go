package paintmodel

import (
	"errors"
	"maps"
	"testing"

	"github.com/sarielhp/relatex/internal/stagefail"
)

func assertRefusal(t *testing.T, err error, want string) {
	t.Helper()
	var failure stagefail.Failure
	ok := errors.As(err, &failure)
	if !ok || failure.Message != want {
		t.Fatalf("got %T %v, want paint refusal %q", err, err, want)
	}
}

func TestParseCMap(t *testing.T) {
	cmap := "begincmap\n2 beginbfchar\n<41> <0041>\n<42> <D835DC00>\nendbfchar\n1 beginbfrange\n<61> <62> <0061>\nendbfrange\nendcmap"
	got, err := parseCMap([]byte(cmap))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"65": "A", "66": "𝐀", "97": "a", "98": "b"}
	if !maps.Equal(got, want) {
		t.Errorf("parseCMap = %v", got)
	}
	_, err = parseCMap([]byte("1 beginbfchar\n<41> <0041> junk\nendbfchar"))
	assertRefusal(t, err, "Unsupported PDF Unicode CMap block")
	_, err = parseCMap([]byte("1 begincidchar <41> 3 endcidchar"))
	assertRefusal(t, err, "Inherited or CID CMaps are unsupported")
}

func TestFontName(t *testing.T) {
	if got := FontName("ABCDEF+CMR-10_x y"); got != "cmr10xy" {
		t.Errorf("FontName = %q", got)
	}
}
