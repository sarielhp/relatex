package pdfpaint

import (
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"strings"
	"time"
	"unicode"

	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/overload"
)

// DocumentTitle is the PDF's document title (Info /Title, read with qpdf), white space folded; "" when the PDF
// has none, is unreadable or qpdf is absent.
func DocumentTitle(pdf string) string {
	tool := command.Resolve("qpdf")
	if tool == "" || pdf == "" {
		return ""
	}
	ctx, cancel := overload.WithRunningTime(context.Background(), 60*time.Second)
	defer cancel()
	data, err := overload.CommandContext(ctx, tool, "--json=2", "--json-key=qpdf", "--json-stream-data=none", pdf).Output()
	var exit *exec.ExitError
	if err != nil && !(errors.As(err, &exit) && exit.ExitCode() == 3) {
		return ""
	}
	var doc qpdfDocumentJSON
	if err := json.Unmarshal(data, &doc); err != nil || len(doc.QPDF) != 2 {
		return ""
	}
	var objects map[string]json.RawMessage
	if err := json.Unmarshal(doc.QPDF[1], &objects); err != nil {
		return ""
	}
	o := destinationObjects(objects)
	var trailerEntry qpdfObjectEntry
	if err := json.Unmarshal(o["trailer"], &trailerEntry); err != nil {
		return ""
	}
	var trailer struct {
		Info string `json:"/Info"`
	}
	if err := json.Unmarshal(trailerEntry.Value, &trailer); err != nil {
		return ""
	}
	var dict struct {
		Title string `json:"/Title"`
	}
	if trailer.Info == "" || !o.decodeRef(trailer.Info, &dict) {
		return ""
	}
	if !strings.HasPrefix(dict.Title, "u:") {
		return ""
	}
	return strings.Join(strings.Fields(dict.Title[2:]), " ")
}

// GenericDocumentTitle reports whether a PDF title names no document: empty, no letter or digit, a placeholder
// ("Untitled", "main", ...), a word processor's prefix, a file name or a path.
func GenericDocumentTitle(title string) bool {
	normalised := strings.Join(strings.Fields(title), " ")
	if normalised == "" {
		return true
	}
	hasLetterOrDigit := false
	for _, r := range normalised {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			hasLetterOrDigit = true
			break
		}
	}
	if !hasLetterOrDigit {
		return true
	}
	lower := strings.ToLower(normalised)
	switch lower {
	case "untitled", "untitled document", "reading copy", "title", "document", "main", "paper", "output", "unknown":
		return true
	}
	if strings.HasPrefix(lower, "microsoft word -") {
		return true
	}
	for _, suffix := range []string{".tex", ".dvi", ".pdf", ".ps", ".doc", ".docx"} {
		if strings.HasSuffix(lower, suffix) {
			return true
		}
	}
	if !strings.Contains(normalised, " ") && strings.ContainsAny(normalised, `/\_`) {
		return true
	}
	return false
}
