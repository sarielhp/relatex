package assets

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/texsandbox"
)

var pagesLine = regexp.MustCompile(`\APages:\s+([1-9][0-9]*)\s*\z`)

// ReadPageCount captures the physical page count and returns evidence and toolchain refusals.
func ReadPageCount(pdf, output string) (_ map[string]any, err error) {
	defer texsandbox.Recover(&err)
	return CapturePageCount(pdf, output), nil
}

// CapturePageCount is PDFPageCount.new.capture(pdf, output:): the PDF's physical page count,
// read by the recorded pdfinfo inside the TeX sandbox, with the proof of how.
func CapturePageCount(pdf, output string) map[string]any {
	if _, err := os.Lstat(output); err == nil {
		fail("Page-count output must be new")
	}
	mkdir(output)
	input := filepath.Join(output, "input.pdf")
	digest := command.FileDigest(pdf)
	copyFile(pdf, input)
	if command.FileDigest(input) != digest {
		fail("PDF changed while counting pages")
	}
	helper := decodeHelper(texsandbox.HelperIdentity("pdfinfo", "-v"))
	if command.FileDigest(helper.path) != helper.sha256 {
		fail("PDF helper identity changed")
	}
	log := filepath.Join(output, "pdfinfo.log")
	engine := command.TeXLiveProgram("lualatex")
	environment := map[string]string{"PATH": command.ToolPath(helper.path), "TEXMFVAR": filepath.Join(output, "var"),
		"TEXMFCACHE": filepath.Join(output, "cache")}
	wrapped := []string{helper.path, input}
	if command.Executable(engine) != "" {
		environment["PATH"] = command.ToolPath(engine)
		wrapped = texsandbox.Current(engine).WrapHelper(wrapped, output, output, environment)
	}
	stage := decodeStage(command.Run(wrapped, output, log, 30*time.Second, environment))
	if !stage.exited(0) || stage.timeout {
		fail("Independent PDF page counting failed")
	}
	text, err := os.ReadFile(log)
	if err != nil {
		fail("%v", err)
	}
	pages := parsePages(string(text))
	if command.FileDigest(pdf) != digest {
		fail("Original PDF changed during page counting")
	}
	if command.FileDigest(helper.path) != helper.sha256 {
		fail("PDF helper changed during counting")
	}
	proof := pageCountProofMap(digest, pages, helper, stage)
	writeJSON(filepath.Join(output, "proof.json"), proof)
	return proof
}

// parsePages is PDFPageCount.parse.
func parsePages(text string) int64 {
	lines := []string{}
	for _, line := range strings.SplitAfter(text, "\n") {
		if strings.HasPrefix(line, "Pages:") {
			lines = append(lines, line)
		}
	}
	if len(lines) != 1 {
		fail("Missing or ambiguous physical PDF page count")
	}
	match := pagesLine.FindStringSubmatch(lines[0])
	if match == nil {
		fail("Missing or ambiguous physical PDF page count")
	}
	pages, err := strconv.ParseInt(match[1], 10, 64)
	if err != nil || pages > 100_000 {
		fail("Missing or ambiguous physical PDF page count")
	}
	return pages
}

func mkdir(path string) {
	if err := os.MkdirAll(path, 0o755); err != nil {
		fail("%v", err)
	}
}

func copyFile(from, to string) {
	data, err := os.ReadFile(from)
	if err != nil {
		fail("%v", err)
	}
	if err := os.WriteFile(to, data, 0o644); err != nil {
		fail("%v", err)
	}
}
