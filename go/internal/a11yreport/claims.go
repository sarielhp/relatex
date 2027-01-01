// Package a11yreport is the export's report page (decision 112, written for every export since the
// accessibility run's decision 51; plan item D3): accessibility.html beside accessibility.json, a
// page an instructor can keep. For each output
// (the HTML page, the EPUB package, the tagged PDF) it states the claim reached or why not, lists
// the open items with their source lines (from the accessibility lint) and what to do, counts where
// the descriptions, the language and the table headers came from, and names the relatex version
// and the date. It is itself accessible: no script, both colour schemes, tables with headers.
package a11yreport

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/figdesc"
	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/pdfua"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

// FileName is the report page, in the export directory beside accessibility.json.
const FileName = "accessibility.html"

// EPUBClaim is the conformance the EPUB package states with the page's (epub.ReadClaim).
const EPUBClaim = "EPUB Accessibility 1.1 - WCAG 2.2 Level AA"

// WebReport is the typed view of accessibility.json that the report page reads.
type WebReport struct {
	Claim, Status, Reason string
	OpenItems             []OpenItem
	Structural            []StructuralRow
}

// OpenItem is one open accessibility finding from axe-core or the structural checks.
type OpenItem struct {
	Source, ID, Criterion string
	Count                 int64
}

// StructuralRow is one row of accessibility.json's structural array.
type StructuralRow struct {
	Check    string
	Count    int64
	Headers  map[string]int
	Attested []AttestedCaption
	// Messages are the row's items that say in words what is open (images_of_text).
	Messages []string
}

// AttestedCaption is a colour-naming caption attested by the author in relatex/hints.json.
type AttestedCaption struct {
	Key, File, Line, Text string
	Kind                  string // author (decision 188) or sampled (reviewed by AI, sampled by the author; decision 202)
}

// Claim is one output's verdict: the standard, the claim reached ("" for none) and why not.
type Claim struct {
	Output, Target, File, Reached string
	Reasons                       []string
}

// Claims are the three outputs' verdicts, in the order the page lists them.
func Claims(in Inputs) []Claim {
	web := resolveWeb(in)
	return []Claim{webClaim(web, in.Accessible), epubClaim(in.EPUB, web, epubStem(in)), taggedClaim(in.Tagged, taggedStem(in))}
}

// epubStem is the stem of the delivered EPUB's file name (<stem>.epub): the main file's, else the
// tagged PDF's file name, else "paper".
func epubStem(in Inputs) string {
	if stem := fileStem(in.Main); stem != "" {
		return stem
	}
	if stem := fileStem(taggedField(in.Tagged, "file")); stem != "" {
		return stem
	}
	return "paper"
}

// taggedStem is the stem of the delivered tagged PDF's file name (<stem>-tagged.pdf): its report's
// file name first, else the main file's, else "paper".
func taggedStem(in Inputs) string {
	if stem := fileStem(taggedField(in.Tagged, "file")); stem != "" {
		return stem
	}
	return epubStem(in)
}

// fileStem is a file name's base without its extension; "" for no name.
func fileStem(name string) string {
	stem := filepath.Base(name)
	for _, extension := range []string{".tex", ".pdf"} {
		if len(stem) > len(extension) && strings.EqualFold(stem[len(stem)-len(extension):], extension) {
			return stem[:len(stem)-len(extension)]
		}
	}
	if strings.EqualFold(stem, ".tex") || strings.EqualFold(stem, ".pdf") {
		return ""
	}
	if extension := filepath.Ext(stem); extension != "" {
		return strings.TrimSuffix(stem, extension)
	}
	if name == "" || stem == "." || stem == "/" {
		return ""
	}
	return stem
}

// webClaim is the HTML page's: accessibility.json's claim, or what keeps it from one.
func webClaim(web *WebReport, accessible bool) Claim {
	claim := Claim{Output: "Web page (HTML)", Target: "WCAG 2.2 Level AA", File: "index.html"}
	if web == nil {
		claim.Reasons = []string{"the page was not measured: convert with --accessible (or --verify-browser)"}
		return claim
	}
	if web.Claim != "" {
		claim.Reached = web.Claim
		return claim
	}
	claim.Reasons = webReasons(web, accessible)
	return claim
}

// webReasons say why accessibility.json makes no claim.
func webReasons(web *WebReport, accessible bool) []string {
	if web.Status != "measured" {
		return []string{fmt.Sprintf("axe-core could not measure the page (%s): %s", web.Status, web.Reason)}
	}
	reasons := make([]string, 0, len(web.OpenItems))
	for _, item := range web.OpenItems {
		reasons = append(reasons, fmt.Sprintf("%s: %d", itemName(item), item.Count))
	}
	if len(reasons) == 0 && !accessible {
		// A standard conversion withholds the claim its measurement earned (author decision, 2026-12-12):
		// no conformance is claimed because the conversion was not run with --accessible.
		reasons = append(reasons, "no conformance is claimed because the conversion was not run with --accessible")
	}
	if len(reasons) == 0 {
		reasons = append(reasons, "not every check ran (both themes and the structural checks are needed)")
	}
	return reasons
}

// itemName is an open item as a reader names it: the check and its WCAG criterion, or the axe rule.
func itemName(item OpenItem) string {
	if item.Source == "axe" {
		return "axe-core rule " + item.ID
	}
	if item.Criterion != "" {
		return fmt.Sprintf("%s (WCAG %s)", checkTitle(item.ID), item.Criterion)
	}
	return checkTitle(item.ID)
}

// epubClaim is the package's: it states EPUB Accessibility 1.1 exactly when the page reaches WCAG
// 2.2 AA (decision 094).
func epubClaim(hasEPUB bool, web *WebReport, stem string) Claim {
	claim := Claim{Output: "EPUB package", Target: EPUBClaim, File: stem + ".epub"}
	switch {
	case !hasEPUB:
		claim.Reasons = []string{"no EPUB was written"}
	case web != nil && web.Claim == htmlkit.WCAGClaim:
		claim.Reached = EPUBClaim
	default:
		claim.Reasons = []string{"the package states its conformance only with the web page's WCAG 2.2 AA claim, which is not reached"}
	}
	return claim
}

// taggedClaim is the tagged PDF's: PDF/UA-2 when its report calls it conforming and kept its
// identification, which it does only beside the web page's claim (decision 112).
func taggedClaim(tagged ojson.Object, stem string) Claim {
	claim := Claim{Output: "Tagged PDF", Target: "PDF/UA-2", File: stem + "-tagged.pdf"}
	if tagged == nil {
		claim.File = ""
		claim.Reasons = []string{"no tagged PDF was built: convert with --accessible (or --pdf-ua)"}
		return claim
	}
	if tagged.Get("status") == "conforming" {
		identification, _ := tagged.Get("identification").(ojson.Object)
		if identification.Get("pdfuaid") == "kept" {
			claim.Reached = "PDF/UA-2"
		} else {
			claim.Reasons = []string{"the tagged PDF conforms, but it claims PDF/UA-2 only beside the web page's WCAG 2.2 AA claim, which is not reached"}
		}
		return claim
	}
	claim.Reasons = []string{fmt.Sprintf("the tagged PDF is %s, not conforming", taggedField(tagged, "status"))}
	for _, found := range pdfua.Diagnostics(tagged) {
		claim.Reasons = append(claim.Reasons, found.Code+": "+found.Message)
	}
	return claim
}

// Provenance is one row of the provenance table: what was counted and how many came from where.
type Provenance struct {
	Subject string
	Counts  map[string]int
}

// Origins are the provenance table's columns: the source (alt keys, \relatexalt, \Description, babel, rules
// under header rows), the sidecar (the author's text), reviewed and unreviewed model drafts, drafts
// reviewed by AI and sampled by the author (decision 202),
// inferred (table headers, decorative images) and detected (the language), and none.
var Origins = []string{"source", "sidecar", "reviewed", "sampled", "model", "inferred", "detected", "none"}

// ProvenanceRows count, for the figures, the document language and the data tables' header rows,
// where each came from.
func ProvenanceRows(in Inputs) []Provenance {
	figureCounts := map[string]int{}
	// A conversion without HTML/PDF has no document: the page then counts no figures.
	for _, provenance := range figureProvenances(in) {
		figureCounts[figureOrigin(provenance)]++
	}
	doc := resolveDocument(in)
	web := resolveWeb(in)
	return []Provenance{{"Figure descriptions", figureCounts}, {"Document language", languageCounts(doc)},
		{"Table header rows", tableCounts(web)}}
}

// figureOrigin is a figure description's column: the sidecar for the author's own entries.
func figureOrigin(provenance string) string {
	switch provenance {
	case "":
		return "none"
	case "author":
		return "sidecar"
	case figdesc.SourceMacro: // \relatexalt (decision 125, amendment 2)
		return "source"
	}
	if slices.Contains(Origins, provenance) {
		return provenance
	}
	return "inferred"
}

// languageCounts is the document language's column: declared in the source (babel, polyglossia, a
// class option, \DocumentMetadata), detected from the text, or none (relatex's default).
func languageCounts(doc *paperdoc.Document) map[string]int {
	source := documentLanguageSource(doc)
	switch source {
	case "", "default":
		return map[string]int{"none": 1}
	case "detected", "inferred":
		return map[string]int{source: 1}
	}
	return map[string]int{"source": 1}
}

// tableCounts are the data tables by where their header row came from, as the structural check's
// table_headers row records it (decision 111): none for the tables it lists without header cells,
// source for headers the author declared (a table hint, the tagging project's keys, a longtable head)
// and inferred for headers read from the typesetting (decisions 111 and 131: booktabs, a rule, group
// headings, bold type in the first row or column).
func tableCounts(web *WebReport) map[string]int {
	counts := map[string]int{"none": 0, "inferred": 0, "source": 0}
	if web == nil {
		return counts
	}
	for _, row := range web.Structural {
		if row.Check != "table_headers" {
			continue
		}
		counts["none"] = int(row.Count)
		for source, number := range row.Headers {
			switch source {
			case tablemodel.HeaderAuthor, tablemodel.HeaderTagging, tablemodel.HeaderLongtable:
				counts["source"] += number
			case tablemodel.HeaderBooktabs, tablemodel.HeaderRule, tablemodel.HeaderSpan, tablemodel.HeaderBold,
				tablemodel.HeaderCorner, tablemodel.HeaderNumeric, tablemodel.HeaderInferred, tablemodel.HeaderFirstColumnInferred,
				tablemodel.HeaderFirstColumnRule, tablemodel.HeaderFirstColumnBold, tablemodel.HeaderFirstColumnSpan,
				tablemodel.HeaderFirstColumnCorner, tablemodel.HeaderFirstColumnPairs:
				counts["inferred"] += number
			}
		}
	}
	return counts
}
