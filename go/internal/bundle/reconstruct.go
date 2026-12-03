package bundle

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/sarielhp/relatex/internal/command"
)

// Reconstruct is PDFReconstruction.new(layout).write(directory): page graphics rebuilt from
// the layout's SVGs with mutool; the original PDF is not used.
func Reconstruct(layout map[string]any, directory string) map[string]any {
	record := layoutFromRecord(layout)
	if layout == nil || !slices.Contains(layoutVersions, record.version.requireValue()) {
		fail("Missing or unsupported reconstruction layout")
	}
	tool := command.Resolve("mutool")
	if tool == "" {
		fail("PDF reconstruction requires mutool")
	}
	check(os.MkdirAll(directory, 0o755))
	toolHash := command.FileDigest(tool)
	count := record.count()
	if count == 0 {
		fail("Reconstruction page inventory is incomplete")
	}
	files := []string{}
	// A stored layout is read part by part (decision 087).
	record.eachPages(func(first int, pages []any) {
		for index, value := range pages {
			page := pageFromRecord(asMap(value))
			if !equalValues(page.number.requireValue(), int64(first+index+1)) {
				fail("Reconstruction page inventory is incomplete")
			}
			name := fmt.Sprintf("page-%06d", page.number.required())
			svg := pageSVG(page, "Reconstruction SVG hash differs")
			check(os.WriteFile(filepath.Join(directory, name+".svg"), svg, 0o644))
			runTool(tool, directory, name, "convert", "-F", "pdf", "-o", name+".pdf", name+".svg")
			files = append(files, name+".pdf")
		}
	})
	runTool(tool, directory, "merge", append([]string{"merge", "-o", "reconstructed.pdf"}, files...)...)
	if command.FileDigest(tool) != toolHash {
		fail("Reconstruction helper changed")
	}
	return reconstructionReceipt{pages: count, helperSHA: toolHash, pdfSHA: record.pdfSHA256.requireValue()}.record()
}

func runTool(tool, directory, name string, arguments ...string) {
	stage, err := command.RunReceipt(append([]string{tool}, arguments...), directory, filepath.Join(directory, name+".log"), 120*time.Second, nil)
	if err != nil {
		panic(err)
	}
	writeJSON(filepath.Join(directory, name+"-stage.json"), stageOrder(stage))
	if !stage.HasExit || stage.Exit != 0 || stage.Timeout {
		fail("Reconstruction %s failed", name)
	}
}
