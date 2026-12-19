package pdfpaint

import (
	"slices"
	"strings"
	"testing"
)

func TestWhitePrefixEndsAtUncertainBackground(t *testing.T) {
	trace := string(fillTrace(`colorspace="DeviceGray" color="1" transform="1 0 0 -1 0 10"`))
	for _, marker := range []string{"", "<fill_image/>", "<fill_image_mask/>", "<fill_shade/>", "<fill_path/>",
		`<fill_text colorspace="DeviceGray" color="0"><span><g unicode="X"/></span></fill_text>`} {
		prefix := strings.Replace(trace, "<fill_text ", marker+"<fill_text ", 1)
		got := traceProof([]byte(prefix), false).LeadingWhite[1]
		if marker == "" && !slices.Equal(got, []WhiteGlyph{{"a", 1, 9}}) || marker != "" && len(got) != 0 {
			t.Fatalf("after %q got %v", marker, got)
		}
	}
	after := strings.Replace(trace, "</group>", "<fill_image/></group>", 1)
	if got := traceProof([]byte(after), false).LeadingWhite[1]; !slices.Equal(got, []WhiteGlyph{{"a", 1, 9}}) {
		t.Fatalf("later image lost the earlier letter: %v", got)
	}
}
