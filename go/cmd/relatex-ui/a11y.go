package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sarielhp/relatex/internal/alttext"
	"github.com/sarielhp/relatex/internal/authordir"
	"github.com/sarielhp/relatex/internal/figdesc"
)

type a11yStatus struct {
	Phase          string        `json:"phase"`
	Step           string        `json:"step"`
	Steps          []stepOutcome `json:"steps"`
	DraftError     string        `json:"draft_error"`
	SidecarError   string        `json:"sidecar_error"`
	UploadApproved bool          `json:"upload_approved"`
	Result         a11yResult    `json:"result"`
}

type a11yResult struct {
	Status           string          `json:"status"`
	VeraPDFStatus    string          `json:"verapdf_status"`
	Losses           int             `json:"losses"`
	HasAccessibility bool            `json:"has_accessibility"`
	TaggedPDF        string          `json:"tagged_pdf"`
	Validated        bool            `json:"validated"`
	OpenItems        []a11yOpenItem  `json:"open_items"`
	Claim            json.RawMessage `json:"claim"`
}

type a11yOpenItem struct {
	ID        string `json:"id"`
	Criterion string `json:"criterion"`
	Count     int    `json:"count"`
	Source    string `json:"source"`
}

type a11yPlace struct {
	File string `json:"file"`
	Line int    `json:"line"`
	Page int    `json:"page"`
}

type a11yFigure struct {
	Key         string `json:"key"`
	ReviewID    string `json:"review_id"`
	DisplayHash string `json:"display_hash"`
	ImageURL    string `json:"image_url"`
	Caption     string `json:"caption"`
	figureDescription
	StatusLabel  string      `json:"status_label"`
	StatusClass  string      `json:"status_class"`
	Recovery     string      `json:"recovery,omitempty"`
	Editable     bool        `json:"editable"`
	SHA256       string      `json:"sha256"`
	Uses         []string    `json:"uses,omitempty"`
	PlacementIDs []string    `json:"placement_ids,omitempty"`
	Places       []a11yPlace `json:"places"`
}

type a11ySaveFigure struct {
	Key          string `json:"key"`
	Alt          string `json:"alt"`
	Long         string `json:"long"`
	Details      string `json:"details"`
	ReviewID     string `json:"review_id"`
	ShownAlt     string `json:"shown_alt"`
	ShownLong    string `json:"shown_long"`
	ShownDetails string `json:"shown_details"`
	SHA256       string `json:"sha256"`
	Approve      bool   `json:"approve"`
}

type a11ySaveRequest struct {
	Figures []a11ySaveFigure `json:"figures"`
}

type a11yPrepareRequest struct {
	AllowUpload *bool `json:"allow_upload"`
}

type a11yDraftRequest struct {
	AllowUpload bool `json:"allow_upload"`
	Redraft     bool `json:"redraft"`
}

// --- phase state (a11yMu and a11yPhase live on app, see main.go) ---

func (a *app) phase() string {
	a.a11yMu.Lock()
	defer a.a11yMu.Unlock()
	return a.phaseLocked()
}

func (a *app) phaseLocked() string {
	if a.a11yPhase == "" {
		return "idle"
	}
	return a.a11yPhase
}

func (a *app) setPhase(phase string) {
	a.a11yMu.Lock()
	a.a11yPhase = phase
	a.a11yMu.Unlock()
}

// beginA11yChain starts a chain and moves the phase to runningPhase, then to okPhase (or "failed")
// when the chain ends. Holding a11yMu across the start keeps the running phase from landing after
// a fast chain's end phase.
func (a *app) beginA11yChain(ctx context.Context, steps []chainStep, runningPhase, okPhase string) error {
	a.a11yMu.Lock()
	previous := a.phaseLocked()
	a.a11yPhase = runningPhase
	err := a.runner.startChain(ctx, a.paperDir, a.relatexBin, steps, func(ok bool) {
		a.setPhase(chainEndPhase(ok, okPhase))
	})
	if err != nil {
		a.a11yPhase = previous
	}
	a.a11yMu.Unlock()
	return err
}

func chainEndPhase(ok bool, okPhase string) string {
	if ok {
		return okPhase
	}
	return "failed"
}

// --- chains ---

func (a *app) prepareSteps(allowUpload bool) []chainStep {
	// Without a user -o, build into a scratch dir beside the product dir: writing to
	// the paper dir would delete the finished --accessible deliverables there.
	output := ""
	if a.outputDir == "" {
		output = filepath.Join(filepath.Dir(a.productDir()), "a11y-prepare")
	}
	return []chainStep{
		{Name: "build", Args: a.appendOutput([]string{a.target, "--html", "--synctex-native"}, output)},
		a.draftStep(allowUpload, false),
	}
}

func (a *app) draftStep(allowUpload, redraft bool) chainStep {
	args := []string{"alt", "draft", a.paperDir}
	if allowUpload {
		args = append(args, "--allow-upload")
	}
	if redraft {
		args = append(args, "--redraft")
	}
	return chainStep{Name: "draft", Args: args, Soft: true}
}

func (a *app) finishSteps() []chainStep {
	reviewPath := filepath.Join(a.paperDir, filepath.FromSlash(authordir.AltReview))
	return []chainStep{
		{Name: "import", Args: a.reviewProductArgs([]string{"alt", "import", reviewPath, "--paper", a.paperDir, "--strict"})},
		{Name: "certify", Args: a.appendOutput([]string{a.target, "--accessible", "--synctex-native"}, "")},
	}
}

// --- handlers ---

func (a *app) handleA11yPage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "GET required", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(a11yHTML))
}

func (a *app) handleA11yStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "GET required", http.StatusMethodNotAllowed)
		return
	}
	writeA11yJSON(w, http.StatusOK, a.a11yStatusSnapshot())
}

func (a *app) handleA11yFigures(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "GET required", http.StatusMethodNotAllowed)
		return
	}
	figures, sidecarErr := a.collectA11yFigures()
	writeA11yJSON(w, http.StatusOK, map[string]any{"figures": figures, "sidecar_error": sidecarErr})
}

func (a *app) handleA11yPrepare(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	var req a11yPrepareRequest
	if !decodeOptionalJSON(w, r, &req) {
		return
	}
	if err := a.beginA11yChain(context.WithoutCancel(r.Context()), a.prepareSteps(a.effectiveAllowUpload(req)), "preparing", "review"); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	writeA11yJSON(w, http.StatusAccepted, map[string]any{"started": true})
}

func (a *app) effectiveAllowUpload(req a11yPrepareRequest) bool {
	if req.AllowUpload != nil {
		return *req.AllowUpload
	}
	return a.allowUpload
}

func (a *app) handleA11yDraft(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	var req a11yDraftRequest
	if !decodeOptionalJSON(w, r, &req) {
		return
	}
	steps := []chainStep{a.draftStep(req.AllowUpload, req.Redraft)}
	if err := a.beginA11yChain(context.WithoutCancel(r.Context()), steps, "preparing", "review"); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	writeA11yJSON(w, http.StatusAccepted, map[string]any{"started": true})
}

func (a *app) handleA11ySave(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	var req a11ySaveRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(&req); err != nil {
		http.Error(w, "invalid JSON: "+err.Error(), http.StatusBadRequest)
		return
	}
	if err := validateSaveFigures(req.Figures); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if msg := a.sidecarError(); msg != "" {
		http.Error(w, msg, http.StatusConflict)
		return
	}
	a.saveReviewFigures(context.WithoutCancel(r.Context()), w, req.Figures)
}

func validateSaveFigures(figures []a11ySaveFigure) error {
	for _, figure := range figures {
		if err := validateFigureKey(figure.Key); err != nil {
			return err
		}
	}
	return nil
}

func (a *app) saveReviewFigures(ctx context.Context, w http.ResponseWriter, figures []a11ySaveFigure) {
	if running, _ := a.runner.status(); running {
		http.Error(w, "a command is already running; wait or cancel it first", http.StatusConflict)
		return
	}
	approved := approvedFigures(figures)
	if err := a.writeReviewFile(approved); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := a.beginA11yChain(ctx, a.finishSteps(), "finishing", "done"); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	writeA11yJSON(w, http.StatusAccepted, map[string]any{"started": true})
}

func approvedFigures(figures []a11ySaveFigure) []a11ySaveFigure {
	approved := []a11ySaveFigure{}
	for _, figure := range figures {
		if figure.Approve {
			approved = append(approved, figure)
		}
	}
	return approved
}

func (a *app) writeReviewFile(figures []a11ySaveFigure) error {
	path := filepath.Join(a.paperDir, filepath.FromSlash(authordir.AltReview))
	content := renderReviewFile(figures, time.Now().Format("2006-01-02"))
	return authordir.WriteFile(path, ".alt-review-*", []byte(content))
}

func (a *app) handlePaperPDF(w http.ResponseWriter, r *http.Request) {
	a.serveA11yPDF(w, r, a.paperPDFPath())
}

func (a *app) handleTaggedPDF(w http.ResponseWriter, r *http.Request) {
	a.serveA11yPDF(w, r, a.findTaggedPDF())
}

func (a *app) serveA11yPDF(w http.ResponseWriter, r *http.Request, path string) {
	if path == "" || !fileExists(path) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Cache-Control", "no-store")
	http.ServeFile(w, r, path)
}

// --- status and result ---

func (a *app) a11yStatusSnapshot() a11yStatus {
	steps, current := a.runner.chainSnapshot()
	if steps == nil {
		steps = []stepOutcome{}
	}
	return a11yStatus{
		Phase:          a.phase(),
		Step:           current,
		Steps:          steps,
		DraftError:     draftError(steps),
		SidecarError:   a.sidecarError(),
		UploadApproved: a.uploadApproved(),
		Result:         a.computeA11yResult(),
	}
}

func draftError(steps []stepOutcome) string {
	for _, step := range steps {
		if step.Name != "draft" || step.Error == "" {
			continue
		}
		lines := step.Lines
		if len(lines) > 20 {
			lines = lines[len(lines)-20:]
		}
		return strings.Join(lines, "\n")
	}
	return ""
}

// sidecarError is the figdesc.Read error text for relatex/alt.toml, or "" when it reads.
func (a *app) sidecarError() string {
	if _, err := figdesc.Read(filepath.Join(a.paperDir, figdesc.FileName)); err != nil {
		return err.Error()
	}
	return ""
}

func (a *app) uploadApproved() bool {
	sidecar, err := figdesc.Read(filepath.Join(a.paperDir, figdesc.FileName))
	return err == nil && sidecar.Approval.Upload
}

func (a *app) computeA11yResult() a11yResult {
	// Figure counts are not read here: the page polls this every second and counts from /api/a11y/figures.
	result := a11yResult{OpenItems: []a11yOpenItem{}}
	applyExportJSON(filepath.Join(a.productDir(), "pdf-ua", "export.json"), &result)
	accessibilityPath := filepath.Join(a.productDir(), "accessibility.json")
	result.HasAccessibility = fileExists(accessibilityPath)
	applyAccessibilityJSON(accessibilityPath, &result)
	result.TaggedPDF = a.findTaggedPDF()
	result.Validated = result.VeraPDFStatus == "passed"
	return result
}

// applyAccessibilityJSON copies the top-level open_items array and the raw claim
// from accessibility.json; a missing or unreadable file leaves the empty list and null claim.
func applyAccessibilityJSON(path string, result *a11yResult) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var report struct {
		OpenItems []a11yOpenItem  `json:"open_items"`
		Claim     json.RawMessage `json:"claim"`
	}
	if json.Unmarshal(data, &report) != nil {
		return
	}
	if report.OpenItems != nil {
		result.OpenItems = report.OpenItems
	}
	if report.Claim != nil {
		result.Claim = report.Claim
	}
}

func applyExportJSON(path string, result *a11yResult) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var report map[string]any
	if json.Unmarshal(data, &report) != nil {
		return
	}
	if status, ok := report["status"].(string); ok {
		result.Status = status
	}
	if vera, ok := report["verapdf"].(map[string]any); ok {
		if status, ok := vera["status"].(string); ok {
			result.VeraPDFStatus = status
		}
	}
	result.Losses = countLosses(report["losses"])
}

func countLosses(value any) int {
	switch losses := value.(type) {
	case []any:
		return len(losses)
	case float64:
		return int(losses)
	}
	return 0
}

// --- figures ---

func (a *app) loadFigures() ([]*figdesc.Figure, *figdesc.Sidecar, string) {
	sidecar, err := figdesc.Read(filepath.Join(a.paperDir, figdesc.FileName))
	errText := ""
	if err != nil {
		errText = err.Error()
	}
	if sidecar == nil {
		sidecar = &figdesc.Sidecar{Entries: map[string]*figdesc.Entry{}}
	}
	doc := readDocumentBundle(filepath.Join(a.productDir(), "document.json.gz"))
	return safeFigures(doc), sidecar, errText
}

func (a *app) collectA11yFigures() ([]a11yFigure, string) {
	figures, sidecar, sidecarErr := a.loadFigures()
	htmlDir := a.figureDir(a.effectiveOutDir(), a.productDir())
	var pages map[string]int
	if index := a.htmlIndexPath(); index != "" {
		pages = imagePages(index)
	}
	synctex := synctexPages(a.synctexFilePath())
	return buildA11yFigures(figures, sidecar, htmlDir, pages, synctex, a.paperDir), sidecarErr
}

func buildA11yFigures(figures []*figdesc.Figure, sidecar *figdesc.Sidecar, htmlDir string, pages map[string]int, synctex synctexIndex, paperDir string) []a11yFigure {
	states := alttext.States(figures, sidecar)
	result := make([]a11yFigure, 0, len(figures))
	for i, figure := range figures {
		result = append(result, buildA11yFigure(figure, sidecar, htmlDir, pages, stateAt(states, i), synctex, paperDir))
	}
	return result
}

func stateAt(states []alttext.Status, i int) alttext.Status {
	if i < len(states) {
		return states[i]
	}
	return alttext.Status{}
}

func buildA11yFigure(f *figdesc.Figure, sidecar *figdesc.Sidecar, htmlDir string, pages map[string]int, state alttext.Status, synctex synctexIndex, paperDir string) a11yFigure {
	fs := buildFigureState(f, sidecar, htmlDir)
	if f.DisplaySHA256 != "" {
		if _, ok := f.VerifiedDisplay(htmlDir); !ok || htmlDir == "" {
			fs.ImageURL = ""
			state.Label, state.Class, state.Recovery = "Picture missing or changed. Convert again before review.", "stale", ""
		}
	}
	return a11yFigure{
		ReviewID: alttext.ReviewID(f, sidecarEntry(sidecar, f.Key)), DisplayHash: f.DisplaySHA256,
		Key: f.Key, ImageURL: fs.ImageURL, Caption: f.Caption, Uses: alttext.PlacementDescriptions(f, state.Entry),
		PlacementIDs:      alttext.PlacementIDs(f, sidecarEntry(sidecar, f.Key)),
		figureDescription: fs.figureDescription,
		StatusLabel:       state.Label, StatusClass: state.Class, Recovery: state.Recovery,
		Editable: state.Class != "stale" && a11yEditable(f, sidecar), SHA256: f.Identity(), Places: a11yPlaces(f, pages, synctex, paperDir),
	}
}

func a11yEditable(f *figdesc.Figure, sidecar *figdesc.Sidecar) bool {
	entry := sidecarEntry(sidecar, f.Key)
	return !f.UsesSourceText(entry) && !(entry != nil && entry.Decorative)
}

func sidecarEntry(sidecar *figdesc.Sidecar, key string) *figdesc.Entry {
	if sidecar == nil {
		return nil
	}
	return sidecar.Entries[key]
}

func a11yPlaces(f *figdesc.Figure, pages map[string]int, synctex synctexIndex, paperDir string) []a11yPlace {
	places := make([]a11yPlace, 0, len(f.IDs))
	for i, id := range f.IDs {
		places = append(places, a11yPlaceFor(f, i, id, pages, synctex, paperDir))
	}
	return places
}

func a11yPlaceFor(f *figdesc.Figure, i int, id string, pages map[string]int, synctex synctexIndex, paperDir string) a11yPlace {
	place := a11yPlace{Page: pages[id]}
	// An unlocated occurrence shortens the group's flat list. Bind the
	// source line to its own image ID before using it for navigation.
	if len(f.Uses) > 0 {
		if len(f.Uses) != len(f.IDs) || len(f.Uses[i].IDs) != 1 || f.Uses[i].IDs[0] != id {
			return place
		}
		f, i = f.Uses[i], 0
	}
	if len(f.Places) == len(f.IDs) {
		place.File = f.Places[i].File
		place.Line = f.Places[i].Line
		if page := synctex.page(paperDir, place.File, place.Line, place.Page); page > 0 {
			place.Page = page
		}
	}
	return place
}

// --- PDF paths ---

// targetStem is the main file's stem: its base name without the extension.
func targetStem(target string) string {
	return strings.TrimSuffix(filepath.Base(target), filepath.Ext(target))
}

// findTaggedPDF is the main file's STEM-tagged.pdf in the output directory (another paper in the same
// directory has its own), else the first *-tagged.pdf there when the target is a directory, else the product's.
func (a *app) findTaggedPDF() string {
	out := a.effectiveOutDir()
	if info, err := os.Stat(a.target); err == nil && !info.IsDir() {
		if path := filepath.Join(out, targetStem(a.target)+"-tagged.pdf"); fileExists(path) {
			return path
		}
		return firstPDF(filepath.Join(a.productDir(), "pdf-ua"), ".pdf", "")
	}
	if path := firstPDF(out, "-tagged.pdf", ""); path != "" {
		return path
	}
	return firstPDF(filepath.Join(a.productDir(), "pdf-ua"), ".pdf", "")
}

func (a *app) paperPDFPath() string {
	return a.mainProductPath(".pdf", "-tagged.pdf")
}

// mainProductPath is the main file's STEM+suffix product in the product dir; for a directory
// target, the first *suffix product there that is not excluded.
func (a *app) mainProductPath(suffix, exclude string) string {
	prod := a.productDir()
	if info, err := os.Stat(a.target); err == nil && info.IsDir() {
		return firstPDF(prod, suffix, exclude)
	}
	return filepath.Join(prod, targetStem(a.target)+suffix)
}

func firstPDF(dir, suffix, exclude string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	for _, entry := range entries {
		if matchesPDF(entry.Name(), entry.IsDir(), suffix, exclude) {
			return filepath.Join(dir, entry.Name())
		}
	}
	return ""
}

func matchesPDF(name string, isDir bool, suffix, exclude string) bool {
	if isDir || !strings.HasSuffix(strings.ToLower(name), strings.ToLower(suffix)) {
		return false
	}
	return exclude == "" || !strings.HasSuffix(name, exclude)
}

// --- review file (the format reviewScript in internal/alttext/reviewform.go writes) ---

func renderReviewFile(figures []a11ySaveFigure, saved string) string {
	var out strings.Builder
	fmt.Fprintf(&out, "# Figure decisions saved from %s. This is not %s: take it in with: relatex alt import FILE (in the paper directory)\n",
		alttext.ReviewName, figdesc.FileName)
	fmt.Fprintf(&out, "[%s]\nsaved = %s\n\n", figdesc.ReviewTable, tomlBasicString(saved))
	for _, figure := range figures {
		writeReviewFigure(&out, figure)
	}
	return out.String()
}

func writeReviewFigure(out *strings.Builder, figure a11ySaveFigure) {
	fmt.Fprintf(out, "[figs.%s]\n", tomlBasicString(figure.Key))
	fields := [][2]string{
		{"alt", figure.Alt}, {"long", figure.Long}, {"details", figure.Details},
		{"shown", figure.ShownAlt}, {"shown_long", figure.ShownLong}, {"shown_details", figure.ShownDetails},
		{"sha256", figure.SHA256},
	}
	if figure.ReviewID != "" {
		fields = append(fields, [2]string{"review_id", figure.ReviewID})
	}
	for _, field := range fields {
		fmt.Fprintf(out, "%s = %s\n", field[0], tomlBasicString(field[1]))
	}
	out.WriteString("\n")
}

// tomlBasicString quotes s as a TOML basic string: backslash and double quote escaped, the usual
// control characters as \b \t \n \f \r, any other control character as \uXXXX, all else verbatim.
func tomlBasicString(s string) string {
	var out strings.Builder
	out.WriteByte('"')
	for _, r := range s {
		writeTOMLChar(&out, r)
	}
	out.WriteByte('"')
	return out.String()
}

var tomlEscapes = map[rune]string{
	'\\': `\\`, '"': `\"`, '\b': `\b`, '\t': `\t`, '\n': `\n`, '\f': `\f`, '\r': `\r`,
}

func writeTOMLChar(out *strings.Builder, r rune) {
	if esc, ok := tomlEscapes[r]; ok {
		out.WriteString(esc)
		return
	}
	if r < 0x20 || r == 0x7f {
		fmt.Fprintf(out, `\u%04X`, r)
		return
	}
	out.WriteRune(r)
}

// --- small HTTP helpers ---

func writeA11yJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encodeJSON(w, value)
}

// encodeJSON writes value as JSON; a failed write (the client went away) is only logged.
func encodeJSON(w io.Writer, value any) {
	if err := json.NewEncoder(w).Encode(value); err != nil {
		fmt.Fprintf(os.Stderr, "relatex-ui: writing a JSON reply: %v\n", err)
	}
}

func decodeOptionalJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if r.Body == nil {
		return true
	}
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(dst)
	if err == io.EOF {
		return true
	}
	if err != nil {
		http.Error(w, "invalid JSON: "+err.Error(), http.StatusBadRequest)
		return false
	}
	return true
}
