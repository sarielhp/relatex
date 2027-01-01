// Package pageverify compares the formulas of a finished web page, as a browser draws them, with the
// ordinary PDF of the same conversion: every printed sign is on the page and no other, and it stands to
// its neighbours as in print. It compares relations, not places: the page is wider, and its fonts are
// not TeX's. It reports and changes nothing.
//
// It is a verifier, so it shares no code with the converter: the packages that make the document or an
// output are never imported (independence_test.go). The printed side is read from the glyph records of
// the build and the lines of the PDF as mutool traces it, the page's side from what the browser paints
// (drawn_formulas.js). Both sides are plain data, so the comparison needs neither a browser nor a PDF.
//
// The rules are those of the Ruby prototype that was tools/page_print, at its last version (tag
// ruby-page-tester-formulas-final, commit 0cdd7fb31), one file for each of its files.
package pageverify
