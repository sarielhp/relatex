package browser

import (
	"math"
	"regexp"
	"strings"
)

// A bitmap shown much smaller than its pixels has a small copy for screens of one pixel a CSS pixel: browsers skip whole rows of the
// bitmap there, and thin lines vanish (html/smallraster.go). The page names the copy beside the picture itself, for those screens only.

var smallCopySource = regexp.MustCompile(`\A(\S+)-1x(?:-\d+)?\.png 1x, (\S+) 1\.5x\z`)

// smallCopy is the file of the small copy an image names and has loaded, "" when it names none. Another srcset, or one that loaded
// anything else, fails.
func smallCopy(image imageObservation, expected string) string {
	if !image.srcset.present {
		return ""
	}
	srcset := image.srcset.stringValue()
	parts := smallCopySource.FindStringSubmatch(srcset)
	at := strings.LastIndexByte(expected, '.')
	rejectIf(parts == nil || at < 0 || parts[1] != expected[:at] || parts[2] != expected, "Unexpected paper image attributes")
	copied, _, _ := strings.Cut(srcset, " ")
	return copied
}

// validateSmallCopy: the copy has one pixel for each pixel the picture is shown at.
func validateSmallCopy(image imageObservation, span imageSpan, base int64) {
	size := pixels
	if span.inCell {
		size = readTableScale(base, image.rem).pixels
	}
	for index, intrinsic := range []field{image.naturalWidth, image.naturalHeight} {
		observed, _ := numberOf(intrinsic.required())
		rejectIf(observed != math.Round(size([]field{span.width, span.height}[index].required())), "Browser changed source raster decoding")
	}
}
