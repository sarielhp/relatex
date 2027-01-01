package main

import (
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/figdesc"
	"github.com/sarielhp/relatex/internal/fspath"
	"github.com/sarielhp/relatex/internal/ojson"
)

// DescriberInfo summarizes the configured AI alt-text describer from global and paper config.
type DescriberInfo struct {
	Configured bool     `json:"configured"`
	Command    []string `json:"command"`
	Endpoint   string   `json:"endpoint"`
	Model      string   `json:"model"`
	Models     []string `json:"models"`
	Uploads    bool     `json:"uploads"`
}

// PaperState is the JSON snapshot served to the UI at GET /api/state.
type PaperState struct {
	PaperDir          string        `json:"paper_dir"`
	Target            string        `json:"target"`
	DisplayName       string        `json:"display_name"`
	OutputDir         string        `json:"output_dir"`
	ProductDir        string        `json:"product_dir"`
	RelatexBin        string        `json:"relatex_bin"`
	Running           bool          `json:"running"`
	ActiveCommand     string        `json:"active_command"`
	HasBuild          bool          `json:"has_build"`
	HasHTML           bool          `json:"has_html"`
	HasEPUB           bool          `json:"has_epub"`
	HasPDFUA          bool          `json:"has_pdfua"`
	HasBrowserCert    bool          `json:"has_browser_cert"`
	HasA11yPage       bool          `json:"has_a11y_page"`
	WebClaim          string        `json:"web_claim"`
	PDFUAStatus       string        `json:"pdfua_status"`
	AxeViolations     int           `json:"axe_violations"`
	WebOpenItems      int           `json:"web_open_items"`
	Figures           []FigureState `json:"figures"`
	Counts            FigureCounts  `json:"counts"`
	Describer         DescriberInfo `json:"describer"`
	RecommendedStep   int           `json:"recommended_step"`
	RecommendedReason string        `json:"recommended_reason"`
}

// figureDescription is shared by the paper summary and accessibility editor.
type figureDescription struct {
	Alt        string `json:"alt"`
	Long       string `json:"long"`
	Details    string `json:"details"`
	Provenance string `json:"provenance"`
}

func descriptionOf(entry *figdesc.Entry) figureDescription {
	return figureDescription{Alt: entry.Alt, Long: entry.Long, Details: entry.Details, Provenance: entry.Provenance}
}

// FigureState describes one figure's alt-text status and image preview path.
type FigureState struct {
	Key     string `json:"key"`
	File    string `json:"file"`
	Caption string `json:"caption"`
	figureDescription
	Decorative  bool   `json:"decorative"`
	Model       string `json:"model"`
	Drafted     string `json:"drafted"`
	RestedOn    string `json:"rested_on"`
	ImageURL    string `json:"image_url"`
	NeedsReview bool   `json:"needs_review"`
	Missing     bool   `json:"missing"`
}

// FigureCounts summarizes figure description coverage.
type FigureCounts struct {
	Total      int `json:"total"`
	Described  int `json:"described"`
	Missing    int `json:"missing"`
	Unreviewed int `json:"unreviewed"`
	Source     int `json:"source"`
}

func (a *app) productDir() string {
	if a.outputDir != "" && fileExists(filepath.Join(a.outputDir, "document.json.gz")) {
		return a.outputDir
	}
	realDir := a.paperDir
	if r, err := fspath.RealAbs(a.paperDir); err == nil {
		realDir = r
	}
	sum := sha256.Sum256([]byte(realDir))
	root := os.Getenv("RELATEX_PROJECTS_DIR")
	if root == "" {
		root = filepath.Join(command.CacheRoot(), "p")
	}
	return filepath.Join(root, hex.EncodeToString(sum[:])[:8], "product")
}

// Review the same product the UI opened, including an explicit export
// outside the project cache. A directory of output formats alone is no bundle.
func (a *app) reviewProductArgs(args []string) []string {
	if product := a.productDir(); fileExists(filepath.Join(product, "document.json.gz")) {
		return append(args, "--output", product)
	}
	return args
}

func (a *app) effectiveOutDir() string {
	if a.outputDir != "" {
		return a.outputDir
	}
	return a.paperDir
}

func (a *app) inspectState() PaperState {
	prod := a.productDir()
	out := a.effectiveOutDir()
	running, activeCmd := a.runner.status()
	st := PaperState{
		PaperDir:      a.paperDir,
		Target:        a.target,
		DisplayName:   filepath.Base(a.target),
		OutputDir:     out,
		ProductDir:    prod,
		RelatexBin:    a.relatexBin,
		Running:       running,
		ActiveCommand: activeCmd,
		HasBuild:      fileExists(filepath.Join(prod, "document.json.gz")),
		HasHTML:       a.findHTMLDir(out, prod) != "",
		HasEPUB:       hasMatchingFile(out, ".epub") || hasMatchingFile(prod, ".epub"),
		HasPDFUA:      hasMatchingFile(out, "-tagged.pdf"),
		HasA11yPage:   a.findA11yPage(out, prod) != "",
		Figures:       []FigureState{},
	}
	readA11yJSON(filepath.Join(prod, "accessibility.json"), &st)
	readPDFUAJSON(filepath.Join(prod, "pdf-ua", "export.json"), &st)
	st.Figures, st.Counts = a.collectFigures(prod, out)
	st.Describer = readDescriberInfo(a.paperDir)
	st.RecommendedStep, st.RecommendedReason = recommendStep(st)
	return st
}

func (a *app) findHTMLDir(out, prod string) string {
	for _, dir := range []string{filepath.Join(prod, "html"), filepath.Join(out, "html")} {
		if fileExists(filepath.Join(dir, "index.html")) {
			return dir
		}
	}
	return ""
}

// A tagged-PDF conversion can have a document bundle with its pictures
// but no HTML export. Use the same root for verification and for /figs/.
func (a *app) figureDir(out, prod string) string {
	if fileExists(filepath.Join(prod, "html", "index.html")) {
		return filepath.Join(prod, "html")
	}
	if fileExists(filepath.Join(prod, "document.json.gz")) {
		if info, err := os.Stat(filepath.Join(prod, "figs")); err == nil && info.IsDir() {
			return prod
		}
	}
	return a.findHTMLDir(out, prod)
}

func (a *app) findA11yPage(out, prod string) string {
	candidates := []string{
		filepath.Join(out, "html", "accessibility.html"),
		filepath.Join(out, "accessibility.html"),
		filepath.Join(prod, "accessibility.html"),
		filepath.Join(prod, "html", "accessibility.html"),
	}
	for _, p := range candidates {
		if fileExists(p) {
			return p
		}
	}
	return ""
}

func readA11yJSON(path string, st *PaperState) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var report map[string]any
	if json.Unmarshal(data, &report) != nil {
		return
	}
	if claim, ok := report["claim"].(string); ok {
		st.WebClaim = claim
	}
	// Measured is not passed: the report claims conformance only when nothing is open.
	st.HasBrowserCert = report["status"] == "measured" && st.WebClaim != ""
	items, _ := report["open_items"].([]any)
	st.WebOpenItems = len(items)
	for _, item := range items {
		if own, ok := item.(map[string]any); ok && own["source"] == "axe" {
			st.AxeViolations++
		}
	}
}

// pdfuaPassed is the status of a tagged PDF that passed its checks.
const pdfuaPassed = "conforming"

func readPDFUAJSON(path string, st *PaperState) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var report map[string]any
	if json.Unmarshal(data, &report) != nil {
		return
	}
	if status, ok := report["status"].(string); ok {
		st.PDFUAStatus = status
		st.HasPDFUA = st.HasPDFUA || status == pdfuaPassed
	}
}

func (a *app) collectFigures(prod, out string) ([]FigureState, FigureCounts) {
	sidecar, _ := figdesc.Read(filepath.Join(a.paperDir, figdesc.FileName))
	doc := readDocumentBundle(filepath.Join(prod, "document.json.gz"))
	figs := safeFigures(doc)
	htmlDir := a.figureDir(out, prod)

	result := make([]FigureState, 0, len(figs))
	seen := make(map[string]bool, len(figs))
	var counts FigureCounts
	for _, f := range figs {
		fs := buildFigureState(f, sidecar, htmlDir)
		result = append(result, fs)
		seen[f.Key] = true
		tallyFigure(&counts, fs)
	}
	if sidecar != nil {
		for _, key := range sidecar.Keys() {
			if seen[key] {
				continue
			}
			fs := sidecarOnlyFigureState(sidecar.Entries[key], htmlDir)
			result = append(result, fs)
			tallyFigure(&counts, fs)
		}
	}
	return result, counts
}

func tallyFigure(counts *FigureCounts, fs FigureState) {
	counts.Total++
	switch {
	case fs.Provenance == "source":
		counts.Source++
		counts.Described++
	case fs.NeedsReview:
		counts.Unreviewed++
	case fs.Missing:
		counts.Missing++
	default:
		counts.Described++
	}
}

func sidecarOnlyFigureState(entry *figdesc.Entry, htmlDir string) FigureState {
	fs := FigureState{
		Key:               entry.Key,
		figureDescription: descriptionOf(entry),
		Decorative:        entry.Decorative,
		Model:             entry.Model,
		Drafted:           entry.Drafted,
		RestedOn:          entry.RestedOn,
	}
	if fs.Provenance == "" {
		fs.Provenance = figdesc.Author
	}
	fs.NeedsReview = fs.Provenance == figdesc.Model
	fs.Missing = strings.TrimSpace(fs.Alt) == "" && !fs.Decorative
	if htmlDir != "" {
		for _, ext := range []string{".svg", ".png", ".jpg", ".jpeg", ".webp"} {
			name := entry.Key + ext
			if fileExists(filepath.Join(htmlDir, "figs", name)) {
				fs.File = "figs/" + name
				fs.ImageURL = "/figs/" + name
				break
			}
		}
	}
	return fs
}

func buildFigureState(f *figdesc.Figure, sidecar *figdesc.Sidecar, htmlDir string) FigureState {
	fs := FigureState{
		Key:     f.Key,
		File:    f.File,
		Caption: f.Caption,
	}
	if htmlDir != "" && f.File != "" && fileExists(filepath.Join(htmlDir, filepath.FromSlash(f.File))) {
		fs.ImageURL = (&url.URL{Path: "/figs/" + strings.TrimPrefix(f.File, "figs/")}).String()
	}
	var entry *figdesc.Entry
	if sidecar != nil {
		entry = sidecar.Entries[f.Key]
	}
	if f.UsesSourceText(entry) {
		fs.Provenance = "source"
		fields, _, _ := f.ReviewText(entry)
		fs.Decorative = fields.Decorative
		if fields.Provenance == figdesc.Inferred {
			fs.Provenance = figdesc.Inferred
		}
		fs.Alt = f.Alt()
		fs.Long = f.Long()
		fs.Details = f.Details()
		return fs
	}
	if entry != nil && (strings.TrimSpace(entry.Alt) != "" || entry.Decorative) {
		fs.figureDescription = descriptionOf(entry)
		fs.Decorative = entry.Decorative
		fs.Model = entry.Model
		fs.Drafted = entry.Drafted
		fs.RestedOn = entry.RestedOn
		if fs.Provenance == "" {
			fs.Provenance = figdesc.Author
		}
		fs.NeedsReview = fs.Provenance == figdesc.Model
		return fs
	}
	// A short description and details can be saved before the alternative.
	// Send them back as shown so strict import can detect subsequent edits.
	if entry != nil {
		fs.figureDescription = descriptionOf(entry)
	}
	fs.Provenance = "missing"
	fs.Missing = true
	return fs
}

func readDocumentBundle(bundlePath string) map[string]any {
	f, err := os.Open(bundlePath)
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil
	}
	defer func() { _ = gz.Close() }()
	decoded, err := ojson.Decode(gz)
	if err != nil {
		return nil
	}
	root, _ := ojson.Plain(decoded).(map[string]any)
	payload, _ := root["payload"].(map[string]any)
	doc, _ := payload["document"].(map[string]any)
	return doc
}

func safeFigures(doc map[string]any) (figs []*figdesc.Figure) {
	if doc == nil {
		return nil
	}
	defer func() {
		if recover() != nil {
			figs = nil
		}
	}()
	return figdesc.Figures("", doc)
}

func recommendStep(st PaperState) (int, string) {
	if !st.HasBuild {
		return 1, "Build the HTML, EPUB, and tagged PDF outputs first (fast pass, skipping browser verification)."
	}
	if st.Counts.Missing > 0 {
		return 3, "Some figures have no description yet. Draft or enter alt text in Step 3 before certifying."
	}
	if st.Counts.Unreviewed > 0 {
		return 3, "Model-drafted figure descriptions are waiting for your review and acceptance in Step 3."
	}
	if st.WebOpenItems > 0 {
		return 5, "The web page was measured and still has open points, so no conformance is claimed. Read accessibility.html in Step 5."
	}
	if st.PDFUAStatus != "" && st.PDFUAStatus != pdfuaPassed {
		return 4, "The tagged PDF did not pass its checks (" + st.PDFUAStatus + "). Run Step 4 (--accessible) again and read its messages."
	}
	if !st.HasBrowserCert {
		return 4, "Outputs and descriptions are ready. Run Step 4 (--accessible) to certify in Chromium and stamp conformance claims."
	}
	return 5, "Conversion is certified. Open accessibility.html or html/index.html in Step 5 to inspect the deliverables."
}

func (a *app) handleFig(w http.ResponseWriter, r *http.Request) {
	rel := cleanSubpath(strings.TrimPrefix(r.URL.Path, "/figs/"))
	if rel == "" {
		http.Error(w, "Invalid figure path", http.StatusBadRequest)
		return
	}
	htmlDir := a.figureDir(a.effectiveOutDir(), a.productDir())
	if htmlDir == "" {
		http.NotFound(w, r)
		return
	}
	file, err := os.OpenInRoot(filepath.Join(htmlDir, "figs"), filepath.FromSlash(rel))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	http.ServeContent(w, r, info.Name(), info.ModTime(), file)
}

func (a *app) handlePreview(w http.ResponseWriter, r *http.Request) {
	rel := cleanSubpath(strings.TrimPrefix(r.URL.Path, "/preview/"))
	if rel == "" {
		rel = "index.html"
	}
	out, prod := a.effectiveOutDir(), a.productDir()
	if rel == "accessibility.html" {
		if p := a.findA11yPage(out, prod); p != "" {
			http.ServeFile(w, r, p)
			return
		}
		http.NotFound(w, r)
		return
	}
	htmlDir := a.findHTMLDir(out, prod)
	if htmlDir == "" {
		http.NotFound(w, r)
		return
	}
	full := filepath.Join(htmlDir, filepath.FromSlash(rel))
	if !fileExists(full) {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, full)
}

func cleanSubpath(raw string) string {
	if raw == "" || strings.HasPrefix(raw, "/") || strings.Contains(raw, "\\") {
		return ""
	}
	cleaned := path.Clean("/" + raw)
	cleaned = strings.TrimPrefix(cleaned, "/")
	if cleaned == "" || cleaned == "." || strings.HasPrefix(cleaned, "..") {
		return ""
	}
	return cleaned
}

func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

func hasMatchingFile(dir, suffix string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), suffix) {
			return true
		}
	}
	return false
}
