package pipeline

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/epub"
	"github.com/sarielhp/relatex/internal/exportwriter"
	"github.com/sarielhp/relatex/internal/ojson"
)

// exportPackage writes the EPUB package when it is selected, after the other formats and the
// browser verification, so it carries the conformance claim of the accessibility report when the
// report makes one (decision 080: a claim only when mechanically true). The results keep the
// order of the selected formats.
func (c *conversion) exportPackage(writer *exportwriter.Writer, payload map[string]any, root string, results ojson.Object) ojson.Object {
	if !slices.Contains(c.options.Formats, "epub") {
		return results
	}
	writer.EPUB.Claim = epub.ReadClaim(filepath.Join(root, "accessibility.json"))
	packaged := c.exportFormat(writer, payload, "epub", root)
	ordered := ojson.Object{}
	for _, format := range c.options.Formats {
		switch {
		case ordered.Has(format):
		case format == "epub":
			ordered = append(ordered, ojson.Pair{format, packaged})
		default:
			ordered = append(ordered, ojson.Pair{format, results.Get(format)})
		}
	}
	return ordered
}

// epubOptions name the EPUB package after the main file, as the PDF is, pin its identifier
// and date to the sources and the build, and give it the PDF's pages (decision 094).
func (c *conversion) epubOptions() epub.Options {
	if !slices.Contains(c.options.Formats, "epub") {
		return epub.Options{}
	}
	source, _ := c.archive.Manifest["zip_sha256"].(string)
	return epub.Options{Name: strings.TrimSuffix(filepath.Base(c.pdf), ".pdf"), Source: source, Modified: epub.ModifiedDate(c.pdf),
		Split: c.options.Split, Pages: c.pageList, PrintSource: epub.PrintSource(c.pdf)}
}
