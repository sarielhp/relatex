package pipeline

import (
	"slices"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/pdffonts"
	"github.com/sarielhp/relatex/internal/pdftag"
	"github.com/sarielhp/relatex/internal/pdfua"
)

func reportWith(codes ...string) ojson.Object {
	found := []pdfua.Diagnostic{}
	for _, code := range codes {
		found = append(found, pdfua.Diagnostic{Code: code, Message: code + " happened"})
	}
	return ojson.Object{{"status", "tagged"}, {"diagnostics", pdfua.DiagnosticList(found)}}
}

// --pdf-ua accepts auto and route2, both route 2 (route 1 was removed); nothing else.
func TestPDFUARoutes(t *testing.T) {
	for _, route := range []string{"auto", "route2"} {
		if !slices.Contains(PDFUARoutes, route) {
			t.Errorf("missing route %q", route)
		}
	}
	if len(PDFUARoutes) != 2 {
		t.Errorf("routes %v", PDFUARoutes)
	}
}

// A truncated list of undescribed graphics counts the rest it leaves out.
func TestUndescribedNamesCountsTheRest(t *testing.T) {
	six := []string{"a.pdf", "b.pdf", "c.pdf", "d.pdf", "e.pdf", "f.pdf"}
	found := route2Diagnostics(pdftag.Report{Undescribed: six})
	if len(found) != 1 || found[0].Code != "pdfua.undescribed" {
		t.Fatalf("diagnostics = %+v", found)
	}
	message := found[0].Message
	if !strings.Contains(message, "6 graphics have no description") || !strings.Contains(message, "e.pdf … (+1 more)") ||
		strings.Contains(message, "f.pdf") {
		t.Errorf("message = %q", message)
	}
	five := route2Diagnostics(pdftag.Report{Undescribed: six[:5]})
	if strings.Contains(five[0].Message, "more)") || !strings.Contains(five[0].Message, "e.pdf)") {
		t.Errorf("five names need no ellipsis: %q", five[0].Message)
	}
	if got := undescribedNames(append(six, "g.pdf")); !strings.Contains(got, "… (+2 more)") {
		t.Errorf("seven names: %q", got)
	}
}

// A header formula that could not be read is named.
func TestUnreadHeaderFormulasAreReported(t *testing.T) {
	found := route2Diagnostics(pdftag.Report{UnreadHeaders: []string{"n-7"}})
	if len(found) != 1 || found[0].Code != "pdfua.header_unread" || !strings.Contains(found[0].Message, "(n-7)") {
		t.Errorf("diagnostics = %+v", found)
	}
}

// A font that took no spaces makes the file unfaithful, and the message names it.
func TestMissingSpacesAreReportedWithTheirFont(t *testing.T) {
	report := pdftag.Report{Reading: pdftag.ReadingReport{Missing: map[string]int{"/Odd: no room for a space": 12}}}
	found := route2Diagnostics(report)
	if report.Faithful() || len(found) != 1 || found[0].Code != "pdfua.unfaithful" ||
		!strings.Contains(found[0].Message, "12 spaces between words or soft hyphens are missing, a voice joins the words: /Odd") {
		t.Errorf("faithful %v, diagnostics = %+v", report.Faithful(), found)
	}
}

// The unwrap's diagnostic names the figure and the face the tagged PDF embeds; without a known
// figure (a font the layout does not attribute) it says an included figure's font.
func TestUnwrappedMessageNamesTheFigureAndItsFace(t *testing.T) {
	unwrapped := pdffonts.Unwrapped{Font: "DCWGQU+CambriaMath", Face: 1, Name: "Cambria Math", Faces: 2,
		Before: 1792664, After: 1574876}
	want := "figure Figures/framework.pdf: font DCWGQU+CambriaMath was embedded as a whole TrueType " +
		"collection (2 faces, 1 792 664 bytes); the tagged PDF embeds its face \"Cambria Math\" alone " +
		"(1 574 876 bytes, glyphs unchanged); re-export the figure with the font embedded as a single font"
	if got := unwrappedMessage(unwrapped, "Figures/framework.pdf"); got != want {
		t.Errorf("message %q, want %q", got, want)
	}
	if got := unwrappedMessage(unwrapped, ""); !strings.HasPrefix(got, "an included figure's font DCWGQU+CambriaMath was") {
		t.Errorf("message without a figure %q", got)
	}
}

func TestUnplacedFiguresAreSeparateFromMissingDescriptions(t *testing.T) {
	r := pdftag.Report{Unplaced: []string{"left.pdf", "right.pdf", "a", "b", "c", "d"}}
	found := route2Diagnostics(r)
	if len(found) != 1 || found[0].Code != "pdfua.unplaced" || found[0].Magnitude != 6 ||
		!strings.Contains(found[0].Message, "left.pdf, right.pdf, a, b, c … (+1 more)") {
		t.Errorf("unplaced figures: %+v", found)
	}
}

func TestValidatorCannotSeeAnOmittedFigure(t *testing.T) {
	pass := pdfua.Validation{Status: "passed"}
	r := pdftag.Report{Images: 2, ImagesPlaced: 1, Unplaced: []string{"transparent.png"}}
	if got := taggedStatus(pass, r); got != "tagged" {
		t.Errorf("unplaced figure earned %q", got)
	}
	found := route2Diagnostics(r)
	if len(found) != 1 || !strings.Contains(found[0].Message, "1 figure (transparent.png)") {
		t.Errorf("missing figure: %+v", found)
	}
	r.ImagesExcluded, r.Unplaced = 1, nil
	if got := taggedStatus(pass, r); got != "conforming" {
		t.Errorf("decorative image changed verdict to %q", got)
	}
}
