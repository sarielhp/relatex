// Package alttext is the author tool for figure descriptions (decision 086): descriptions drafted
// into the sidecar relatex/alt.toml by a command the author configures, and the review page that
// turns a draft into the author's text. The sidecar and the figures it describes are the document
// model's (figdesc). relatex never edits the LaTeX source, never replaces an entry the author
// wrote or reviewed, and holds no network code or keys.
package alttext

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/figdesc"
	"github.com/sarielhp/relatex/internal/overload"
	"github.com/sarielhp/relatex/internal/pdfpage"
)

// PromptVersion names the instructions a draft was made with; a new version may redraft. Version 2
// asks for a long description of a complex figure after the alternative (decision 110); version 3
// adds the figure's geometry and asks to describe only what is visible (decision 123); version 4
// uses the printed labels, keeps coordinates and styles out of the prose and states the geometry's
// orientation (the figure A/B, plans/status/2026-11-11-figure-ab); version 5 asks for a short,
// purpose-first alternative and a long description of at most five short lines (the A/B v2 grading);
// version 6 asks for a short description of at most 40 words and, only when a reader following the
// text needs more, details (decision 125); version 7 bans the openings the figure-type survey found
// (purpose clauses, imperatives, "Illustrates"), asks for concrete content (axes with ranges, counts,
// values the picture prints), keeps a single panel to its own content and the purpose to what the
// picture shows, and asks for complete sentences (decision 133); version 8 adds which picture of its
// figure the describer sees: its place, subcaption, or Ipe view, layers and labels (decision 133);
// version 9 gives plot values only where the picture prints them, calls an axis logarithmic only by
// its tick labels, states connections only where drawn, and says OCR text may be wrong (decision 138); version 10 describes only what is visible or stated, gives a purpose only in the text's words, draws no conclusions, takes names only from printed labels and says "unlabeled" for the rest (decision 138, amended; plans/status/2026-11-16-a11y-night/describer-prompt.md); version 11 explains the geometry's fit lines under a run of alike markers and the shape cap, and asks to look at the picture again for each statement (plans/figure-descriptions-2026-11-30.md, measured blind); version 12 says tick labels are marks, not where an axis or the data begin and end (round 3: 14 of the 96 errors the two graders found).
// Version 13 uses the geometry's counts for omitted paths and runs without guessing run sizes.
const PromptVersion = "relatex-alt-13"

// Length limits a draft is held to (decisions 123, 125): an answer over them is asked again once
// with shortenNote appended to the prompt, and is kept as it is, never cut, when still over. They
// leave room above the prompt's own limits (150 characters, 40 and 150 words).
const (
	altCharLimit     = 200
	longWordLimit    = 60
	detailsWordLimit = 200
)

// detailsLabel opens the optional third part of a describer's answer (decision 125).
const detailsLabel = "Details:"

// shortenNote is appended to the prompt when a describer answer is over the length limits.
const shortenNote = "\nYour previous answer was too long. Shorten to the limits: the alternative one sentence of at most 150 characters, " +
	"the short description at most 40 words, the details (only when needed) at most 150 words.\n"

// Description is a describer's answer in its parts (decisions 110, 125): the alternative, the short
// description and the optional details.
type Description struct {
	Alt, Long, Details string
}

// TooLong reports an alternative over altCharLimit characters, a short description over
// longWordLimit words or details over detailsWordLimit words.
func (d Description) TooLong() bool {
	return len([]rune(d.Alt)) > altCharLimit || len(strings.Fields(d.Long)) > longWordLimit ||
		len(strings.Fields(d.Details)) > detailsWordLimit
}

// Render a PDF view at up to 200 dpi, within the describer's 2000-pixel long side.
const (
	rasterDPI     = 200
	rasterMaxSide = 2000
)

// describerOutputLimit bounds what a describer may print: an alternative is a few sentences.
const describerOutputLimit = 64 * 1024

// Drafter runs the author's describing command over the figures that need a draft.
type Drafter struct {
	Root     string        // repository root where schemas/ lives
	Product  string        // the conversion's directory, whose PDF shows a figure described as a whole
	Command  []string      // the program and its arguments; the figure file is appended
	Model    string        // the name the drafts record
	Timeout  time.Duration // per figure
	Today    string        // the date drafts record, YYYY-MM-DD
	Limit    int           // the most figures sent in one run; 0 sends all
	Redraft  bool          // send figures whose draft is current again
	Drawings Drawer        // describes drawings without the describer; nil: every figure is sent
	Notify   func(key, outcome string)
	Env      []string // extra NAME=VALUE variables for the command (the describer's settings)

	scans map[string]Geometry // figure geometry by identity and scanner version, for this run
	temp  string              // the run's own temporary directory, made by Run and removed after it
}

// Outcome lists the figures by what drafting did with them.
type Outcome struct {
	Drafted     []string         // sent and described
	Undescribed []map[string]any // figures TeX did not explain (RunDrawings)
	Reused      []string         // described by an entry for the same bytes under another name
	Cached      []string         // a draft for these bytes was there already
	Kept        []string         // the author's or a reviewed entry, never replaced
	Stale       []string         // kept, but written for other bytes than the figure has now
	Waiting     []string         // beyond the limit; the next run sends them
	TooLong     []string         // drafted, but over the length limits after asking again (alt.too_long)
	Failed      []map[string]any
}

// preexisting keeps the figures the sidecar already settles (from the source, from another provenance, or
// a matching draft without a redraft) and reports whether the figure was kept.
func (d *Drafter) preexisting(figure *figdesc.Figure, entry *figdesc.Entry, outcome *Outcome) bool {
	switch {
	case figure.FromSource() || figure.FromMacro() || (figure.InferredDecoration() && figure.UsesSourceText(entry)):
		outcome.Kept = append(outcome.Kept, figure.Key)
		return true
	case entry != nil && entry.Provenance != figdesc.Model:
		outcome.Kept = append(outcome.Kept, figure.Key)
		if entry.SHA256 != "" && !entry.Matches(figure.Identity()) {
			outcome.Stale = append(outcome.Stale, figure.Key)
		}
		return true
	case figure.MixedViews():
		// One keyed draft could never be verified for every placement.
		reason := "Different pictures share this key. " + sourceCorrection
		outcome.Failed = append(outcome.Failed, map[string]any{"figure": figure.Key, "reason": reason})
		d.notify(figure.Key, "skipped: "+reason)
		return true
	case !d.Redraft && entry != nil && entry.Matches(figure.Identity()) && figdesc.Normalize(entry.Alt) != "":
		outcome.Cached = append(outcome.Cached, figure.Key)
		return true
	}
	return false
}

// Run drafts what the figures of document need into sidecar, saving it after every figure so an
// interrupted run keeps what it had.
func (d *Drafter) Run(document map[string]any, sidecar *figdesc.Sidecar) (Outcome, error) {
	outcome := Outcome{}
	d.temp = command.Scratch("alt-draft-")
	defer func() { _ = os.RemoveAll(d.temp) }()
	langObj, _ := document["language"].(map[string]any)
	language, _ := langObj["tag"].(string)
	sent := 0
	figures := sidecar.NameWholes(figdesc.Figures(d.Root, document))
	ambiguous := sidecar.LegacyCropDrafts(figures)
	for index, figure := range figures {
		entry := sidecar.Entries[figure.Key]
		identity := figure.Identity()
		if d.preexisting(figure, entry, &outcome) {
			continue
		}
		if other := sidecar.BySHA(identity, figure.Key, ambiguous); other != nil && !d.Redraft {
			if err := d.reuseDraft(sidecar, figure, other, &outcome); err != nil {
				return outcome, err
			}
			continue
		}
		described, err := d.drawFirst(figure, sidecar, identity, &outcome)
		if err != nil {
			return outcome, err
		}
		if described {
			continue
		}
		if d.Limit > 0 && sent >= d.Limit {
			outcome.Waiting = append(outcome.Waiting, figure.Key)
			continue
		}
		sent++
		d.notify(figure.Key, fmt.Sprintf("drafting (%d/%d)...", index+1, len(figures)))
		description, answered, err := d.describeShort(document, figure, language)
		if err != nil {
			outcome.Failed = append(outcome.Failed, map[string]any{"figure": figure.Key, "reason": err.Error()})
			d.notify(figure.Key, "failed: "+err.Error())
			continue
		}
		if description.TooLong() {
			outcome.TooLong = append(outcome.TooLong, figure.Key)
		}
		draft := figdesc.Entry{Key: figure.Key, Alt: description.Alt, Long: description.Long, Details: description.Details, Model: d.modelOf(answered),
			SHA256: identity, Prompt: PromptVersion, Drafted: d.Today, RestedOn: answered.restedOn, Covers: figure.Whole()}
		if err := d.save(sidecar, draft); err != nil {
			return outcome, err
		}
		outcome.Drafted = append(outcome.Drafted, figure.Key)
		d.notify(figure.Key, draftedNotice(draft))
	}
	return outcome, nil
}

// reuseDraft copies a draft of the same bytes under this figure's name, as a draft to review again.
func (d *Drafter) reuseDraft(sidecar *figdesc.Sidecar, figure *figdesc.Figure, other *figdesc.Entry, outcome *Outcome) error {
	draft := figdesc.Entry{Key: figure.Key, Alt: other.Alt, Long: other.Long, Details: other.Details, Model: other.Model,
		SHA256: figure.Identity(), Prompt: other.Prompt, Drafted: other.Drafted, RestedOn: other.RestedOn, Covers: figure.Whole()}
	if err := d.save(sidecar, draft); err != nil {
		return err
	}
	outcome.Reused = append(outcome.Reused, figure.Key)
	d.notify(figure.Key, "reused: "+draft.Alt)
	return nil
}

func draftedNotice(draft figdesc.Entry) string {
	if draft.Model != "" {
		return fmt.Sprintf("drafted (%s): %s", draft.Model, draft.Alt)
	}
	return "drafted: " + draft.Alt
}

// answer is one run of the describing command: what it printed, what the draft rests on, and the
// model the command reported as the one that answered ("" when it reported none).
type answer struct {
	text, restedOn, model string
}

// modelOf is the model a draft records: the one the command reported as answering, else the
// configured name (decision 133).
func (d *Drafter) modelOf(a answer) string {
	if a.model != "" {
		return a.model
	}
	return d.Model
}

// describeShort describes the figure and, when the answer is over the length limits, asks once
// more with shortenNote; a second answer that fails or is empty leaves the first one. The answer it
// returns is the run whose text it keeps, so the draft names the model that wrote that text.
func (d *Drafter) describeShort(document map[string]any, figure *figdesc.Figure, language string) (Description, answer, error) {
	first, err := d.describe(document, figure, language, "")
	if err != nil {
		return Description{}, answer{}, err
	}
	description := SplitDescription(first.text)
	if !description.TooLong() {
		return description, first, nil
	}
	d.notify(figure.Key, "over the length limits; asking again")
	again, err := d.describe(document, figure, language, shortenNote)
	if err != nil {
		return description, first, nil
	}
	return SplitDescription(again.text), again, nil
}

func (d *Drafter) save(sidecar *figdesc.Sidecar, draft figdesc.Entry) error {
	if !strings.Contains(draft.SHA256, "#") {
		draft.View = "whole"
	}
	if err := sidecar.PutDraft(draft); err != nil {
		return err
	}
	return sidecar.Write()
}

func (d *Drafter) notify(key, outcome string) {
	if d.Notify != nil {
		d.Notify(key, outcome)
	}
}

// describe runs the command on one figure: the picture as its last argument and in
// RELATEX_FIGURE, the prompt on its standard input, the parts of the prompt in the environment.
// A vector figure's geometry is in the prompt and in the file RELATEX_FIGURE_GEOMETRY (decision 123).
// What it prints is the description; the model it names in the file RELATEX_DESCRIBER_MODEL_FILE is
// the one that answered (decision 133).
func (d *Drafter) describe(document map[string]any, figure *figdesc.Figure, language, note string) (answer, error) {
	directory, err := os.MkdirTemp(d.temp, "figure-")
	if err != nil {
		return answer{}, err
	}
	defer func() { _ = os.RemoveAll(directory) }()
	path, mime, err := d.figureImage(document, figure, directory)
	if err != nil {
		return answer{}, err
	}
	geometry := Geometry{RestedOn: wholeRested}
	if !figure.Whole() {
		geometry = d.geometry(document, figure)
	}
	geometryPath := ""
	if geometry.Text != "" {
		geometryPath = filepath.Join(directory, geometryFile)
		if err := os.WriteFile(geometryPath, []byte(geometry.Text), 0o600); err != nil {
			return answer{}, err
		}
	}
	modelPath := filepath.Join(directory, modelFile)
	limited, cancel := overload.WithRunningTime(context.Background(), d.Timeout)
	defer cancel()
	run := overload.CommandContext(limited, d.Command[0], append(append([]string{}, d.Command[1:]...), path)...)
	run.Dir = directory
	run.Env = append(os.Environ(), "RELATEX_FIGURE="+path, "RELATEX_FIGURE_TYPE="+mime, "RELATEX_FIGURE_NAME="+figure.Key,
		"RELATEX_CAPTION="+figure.Caption, "RELATEX_CONTEXT="+figure.Context, "RELATEX_LANGUAGE="+language,
		"RELATEX_PROMPT_VERSION="+PromptVersion, "RELATEX_FIGURE_GEOMETRY="+geometryPath,
		"RELATEX_DESCRIBER_MODEL_FILE="+modelPath)
	run.Env = append(run.Env, d.Env...)
	run.Stdin = strings.NewReader(Prompt(figure, language, geometry) + note)
	var stdout, stderr bytes.Buffer
	run.Stdout, run.Stderr = &stdout, &stderr
	if err := runWithAll(run); err != nil {
		if errors.Is(limited.Err(), context.DeadlineExceeded) {
			return answer{}, fmt.Errorf("no answer within %s", d.Timeout)
		}
		return answer{}, fmt.Errorf("%w%s", err, lastLine(stderr.String()))
	}
	if stdout.Len() > describerOutputLimit {
		return answer{}, fmt.Errorf("printed %d bytes; a description is a few sentences", stdout.Len())
	}
	text := strings.TrimSpace(stdout.String())
	if SplitDescription(text).Alt == "" {
		return answer{}, fmt.Errorf("printed no description%s", lastLine(stderr.String()))
	}
	return answer{text: text, restedOn: geometry.RestedOn, model: answeringModel(modelPath)}, nil
}

// leftoverTime is how long a program that a stopped command has started may hold its output open.
const leftoverTime = 2 * time.Second

// runWithAll runs a command in a group of its own, so that the end of its time ends the programs it has started too (a script's curl).
func runWithAll(run *exec.Cmd) error {
	var leader atomic.Pointer[command.Group]
	run.Cancel = func() error {
		if group := leader.Load(); group != nil {
			group.Kill()
			return nil
		}
		return run.Process.Kill()
	}
	run.WaitDelay = leftoverTime
	group, err := command.StartGroup(run)
	if err != nil {
		return err
	}
	leader.Store(group)
	defer group.Close()
	defer group.Kill()
	return run.Wait()
}

// modelFile is the file in the run's directory where the command may name the model that answered.
const modelFile = "answered-model"

// modelNameLimit bounds a reported model name; a longer first line is not a name.
const modelNameLimit = 200

// answeringModel is the model name the command wrote to path: its first line, trimmed, when that is
// a plain name (printable, without white space, quotes or backslashes, at most modelNameLimit
// bytes); "" otherwise (no file, or not a name), and the draft then records the configured name.
func answeringModel(path string) string {
	data, err := os.ReadFile(path)
	if err != nil || len(data) > 4*modelNameLimit {
		return ""
	}
	name, _, _ := strings.Cut(string(data), "\n")
	name = strings.TrimSpace(name)
	plain := func(r rune) bool { return r <= ' ' || r == 0x7f || r == '"' || r == '\\' || !unicode.IsPrint(r) }
	if name == "" || len(name) > modelNameLimit || strings.ContainsFunc(name, plain) {
		return ""
	}
	return name
}

// paragraphBreak is an empty line between two paragraphs of a describer's answer.
var paragraphBreak = regexp.MustCompile(`\n[ \t\r]*\n`)

// SplitDescription is a describer's answer in its parts, each on one line: the alternative is its
// first paragraph; the paragraphs after it are the short description (decision 110), up to one that
// starts with "Details:", which with the rest is the details (decision 125), without the label.
// Details given without a short description are the short description: details only extend one.
func SplitDescription(text string) Description {
	paragraphs := paragraphBreak.Split(strings.TrimSpace(text), -1)
	description := Description{Alt: figdesc.Normalize(paragraphs[0])}
	short, details := []string{}, []string{}
	for _, paragraph := range paragraphs[1:] {
		trimmed := strings.TrimSpace(paragraph)
		if len(details) == 0 && strings.HasPrefix(trimmed, detailsLabel) {
			trimmed = strings.TrimPrefix(trimmed, detailsLabel)
			details = append(details, trimmed)
			continue
		}
		if len(details) > 0 {
			details = append(details, trimmed)
		} else {
			short = append(short, trimmed)
		}
	}
	description.Long = figdesc.Normalize(strings.Join(short, " "))
	description.Details = figdesc.Normalize(strings.Join(details, " "))
	if description.Long == "" {
		description.Long, description.Details = description.Details, ""
	}
	return description
}

func lastLine(text string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	if last := strings.TrimSpace(lines[len(lines)-1]); last != "" {
		return ": " + last
	}
	return ""
}

// figureImage is the picture of a figure for the describer: the figure's own, or the printed page's part for one described as a whole.
func (d *Drafter) figureImage(document map[string]any, figure *figdesc.Figure, directory string) (string, string, error) {
	if figure.Whole() {
		return wholeImage(document, figure, d.Product, directory)
	}
	return writeImage(document, figure, directory)
}

// placeImage puts the figure in directory as a file a describer can read: PNG and JPEG as they
// are, a PDF rendered to PNG (the PDF itself when pdftocairo is missing or fails), anything
// else as it is. A PDF is rendered at the figure's own page and box (decision 123). It returns
// the file and its MIME type.
func placeImage(document map[string]any, figure *figdesc.Figure, directory string) (string, string, error) {
	data, mime := figure.Image(document)
	extension := map[string]string{"image/png": ".png", "image/jpeg": ".jpg", "application/pdf": ".pdf",
		"image/svg+xml": ".svg"}[mime]
	path := filepath.Join(directory, "figure"+extension)
	if mime == "application/pdf" {
		data = pdfpage.WholePaper(data, max(1, figure.Page))
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return "", "", err
	}
	if mime != "application/pdf" {
		return path, mime, nil
	}
	tool := command.Resolve("pdftocairo")
	if tool == "" {
		return path, mime, nil
	}
	target := filepath.Join(directory, "figure")
	render := overload.Command(tool, rasterArgs(figure, path, target)...)
	if render.Run() != nil {
		return path, mime, nil
	}
	return target + ".png", "image/png", nil
}

// rasterArgs are pdftocairo's arguments for the figure's page and box (decision 123): the whole
// page, page one only, and for a view a crop of the placement's box, whose coordinates are from the
// page box the geometry was measured in. A whole page is rendered in the box the paper shows (the
// crop box, graphicx's default; decision 123 amendment 3), as its geometry is read: the media box
// may hold leftovers of the drawing program around the figure, which the paper never prints.
func rasterArgs(figure *figdesc.Figure, path, target string) []string {
	page := max(1, figure.Page)
	number := strconv.Itoa(page)
	args := []string{"-png", "-singlefile", "-f", number, "-l", number}
	// pdftocairo renders only the media and crop boxes; a view measured in another box renders whole.
	view := len(figure.Box) == 4 && slices.Contains([]string{"", "mediabox", "cropbox"}, figure.PageBox)
	pageBoxName := "mediabox"
	if figure.PageBox == "cropbox" || (figure.PageBox == "" && !view) {
		args = append(args, "-cropbox")
		pageBoxName = "cropbox"
	}
	if view {
		box := figure.Box
		side := max(box[2]-box[0], box[3]-box[1])
		dpi := min(float64(rasterDPI), rasterMaxSide*72/max(1, side))
		args = append(args, "-r", strconv.FormatFloat(dpi, 'f', -1, 64))
		x, y, width, height := cropPixels(box, dpi)
		args = append(args, "-x", strconv.Itoa(x), "-y", strconv.Itoa(y), "-W", strconv.Itoa(width), "-H", strconv.Itoa(height))
	} else if box, ok := filePageBox(path, page, pageBoxName); ok && max(box.Width(), box.Height())*rasterDPI <= rasterMaxSide*72 {
		args = append(args, "-r", strconv.Itoa(rasterDPI))
	} else {
		args = append(args, "-scale-to", strconv.Itoa(rasterMaxSide))
	}
	return append(args, path, target)
}

// cropPixels is a box in bp from the page's top-left corner as pdftocairo's crop integers: pixels
// at the resolution used for this view.
func cropPixels(box []float64, dpi float64) (int, int, int, int) {
	pixels := func(bp float64) int { return int(math.Round(bp * dpi / 72)) }
	x, y := pixels(box[0]), pixels(box[1])
	width, height := pixels(box[2])-x, pixels(box[3])-y
	if width < 1 {
		width = 1
	}
	if height < 1 {
		height = 1
	}
	return x, y, width, height
}

// Prompt is the instruction the describer receives on its standard input: what a good
// alternative for a figure in a mathematical paper is, then the figure's caption and the text
// around each reference to it, and the geometry of a vector figure (decision 123).
func Prompt(figure *figdesc.Figure, language string, geometry Geometry) string {
	var out strings.Builder
	out.WriteString(promptText)
	if language != "" {
		out.WriteString("\nWrite in the document's language: " + language + ".\n")
	}
	out.WriteString("\nCaption:\n" + orNone(figure.Caption) + "\n\n")
	if figure.Whole() {
		out.WriteString(fmt.Sprintf(wholeNote, figure.Panel.Count))
	}
	if panelKnown(figure.Panel, geometry) {
		out.WriteString("Which picture of the figure this is:\n" + panelText(figure.Panel, geometry) + "\n\n")
	}
	out.WriteString("Text around each reference to the figure:\n" + references(figure.Citations) + "\n")
	if geometry.Text != "" {
		out.WriteString("\nGeometry of the figure (read from its file; x to the right, y up, 0-100 along the longer side):\n" + strings.TrimRight(geometry.Text, "\n") + "\n")
	}
	return out.String()
}

// panelKnown says whether the prompt names which picture of its figure this is (decision 138): only
// when the figure prints a subcaption for it (or its group) or it is a view of an Ipe file with
// several views. Measured blind, the section helped there and hurt where it could only say that
// nothing is known (picture i of n without subcaption).
func panelKnown(panel figdesc.Panel, geometry Geometry) bool {
	return panel.Subcaption != "" || panel.RowText != "" || strings.Contains(geometry.View, " view ")
}

// panelText says which picture of its figure the describer sees (decision 133): its place among
// the figure's pictures and its subcaption, and for a view of an Ipe file with several views, the
// view, its layers and its labels.
func panelText(panel figdesc.Panel, geometry Geometry) string {
	text := "This picture is " + panel.Describe()
	if !strings.Contains(geometry.View, " view ") {
		return text
	}
	text += "\nIt is " + geometry.View + " of its Ipe file"
	if len(geometry.Layers) > 0 {
		text += ", showing the layers " + strings.Join(geometry.Layers, ", ")
	}
	if len(geometry.Labels) > 0 {
		text += "; its labels: " + strings.Join(geometry.Labels, ", ")
	}
	return text + "."
}

// references numbers the citation windows, one per reference to the figure.
func references(citations []string) string {
	if len(citations) == 0 {
		return "(none)"
	}
	var out strings.Builder
	for i, window := range citations {
		if i > 0 {
			out.WriteString("\n\n")
		}
		fmt.Fprintf(&out, "%d. %s", i+1, orNone(window))
	}
	return out.String()
}

func orNone(text string) string {
	if strings.TrimSpace(text) == "" {
		return "(none)"
	}
	return text
}

// wholeNote tells the describer that it sees a figure of many pictures, of which no picture gets a text of its own (decision 256).
const wholeNote = "This is a whole figure of %d pictures, as printed, with the heads of its rows and columns where it has some. Your text is the only one " +
	"for all of them: say how they are arranged, what the rows and columns stand for, and what the comparison shows; do not go through the " +
	"pictures one by one.\n\n"

const promptText = `You write the text alternative (alt text) of a figure in a mathematical or scientific paper,
for a reader who cannot see it: someone listening to a screen reader or reading braille. Short
texts serve that reader best: a long, tedious one loses the listener. A useful text is concrete:
it says what is drawn and what can be read from it, not that something is drawn.

Answer in two or three paragraphs, separated by one empty line:

1. The alternative: one sentence of at most 150 characters naming what the picture is and its
   main content, for example "Log-log plot of running time against n for three solvers; the
   new one is fastest above n = 1000."
2. A short description: at most 40 words in complete sentences that add to the alternative
   (never repeat it). Its first word names something in the picture; for example "The shaded
   region is the separator. Its vertices split the rest of the planar graph into two parts."
   For a plot: the axes with their quantities and their first and last tick labels ("ticks from
   2005 to 2013": the axis and the data may run past them, so never say the axis or the data
   run from the first to the last tick unless they plainly end there), and the
   trend in words, with a value only where the picture prints it or a curve plainly meets a
   labelled tick (leave out a value you would have to estimate). For a diagram: its main parts,
   how many there are (from the geometry) and how they connect.
3. Only when a reader following the text needs more (a construction a proof walks through, a
   table-like or step-by-step figure, several panels, values the text relies on): a paragraph
   that starts with "Details:" and gives what the picture contains in at most 150 words: labels,
   counts, values, each panel in turn. Never retell the caption. Otherwise print no third
   paragraph.

- Banned openings for every part: "Shows", "Illustrates", "Demonstrates", "Depicts",
  "Visualizes", "Presents", "Displays", "This figure", "The figure", "Image of", "Figure
  showing", "Supports", a purpose clause ("To compare ...", "For ..."), an imperative
  ("Compare ...", "Prove ...") or a heading followed by a colon ("Purpose:", "Overview:").
- Describe only what is visible in the picture and what the caption or the text states. Say what
  the figure is for or what it means only in the caption's or the text's words ("The text says
  this shows ..."), and leave the purpose out when they do not say it. Draw no conclusion of
  your own: not that curves agree, a method wins, a trend is "close" or "best", or a part
  "represents" or "combines" something, unless the caption or the text says so. Never tell a
  story the picture cannot show (a process over time in one still image, a comparison with
  something not in the picture, a step of a proof).
- Take every name from the picture's printed labels, the caption or the text: a material, a
  method, a phase, a quantity, a unit, a solver. Do not complete, translate or guess one (a
  curve labelled "vac" stays "vac"); when a part has no label, call it "unlabeled" and describe
  its look or place. Add no domain fact that is not printed or stated.
- The image may be only one panel or view of the figure while the caption and the text speak
  of all of them. Describe only what this image contains. Name its panel (letter or position)
  only when the input says which one it is ("Which picture of the figure this is" below, when
  given: its subcaption, or an Ipe view with its layers and labels); never guess it, never give
  this image the content or conclusion of other panels.
- Give counts that a reader would otherwise have to ask for (vertices, curves, points, panels),
  taken from the geometry when there is one; mention colour only when it tells things apart.
- Call an axis logarithmic only when its tick labels grow by a constant factor (1, 10, 100 or
  10^k); judge each axis on its own.
- Say that two parts are connected only where a drawn line or arrow joins them, and give an
  arrow's direction from its tail to its head. Call parts parallel, aligned, in sequence or
  merging only when the drawn lines make them so; when a layout is hard to follow, list the
  parts and the lines you are sure of and stop there.
- Use the figure's own terms and symbols from the caption and the text as they are printed
  (T*, not "T star"); write no LaTeX.
- When a geometry of the figure follows, trust it over the picture for counts and labels: it is
  read exactly from the figure file. Text marked "read by OCR" is different: a program read it
  from the picture and may miss or misread words (a lost minus sign, a skipped tick label); use
  it for the wording of small print and check its numbers against the picture. Use the picture
  for the overall layout.
- A "fit" line under a group of alike markers says which curve the markers follow (a line, a
  quadratic, a cubic or a circle, or one curve read left to right) and how many lie off it; use
  its counts and its trend words ("rising then falling"), never its coordinates. "Not on one
  curve" means the markers are spread out. When the geometry leaves shapes out, use the counts
  in each "plus 5 more not listed (3 alike runs, 2 paths)" line for the units it names.
  Do not guess how many members are in the omitted runs.
- Name each label by its printed text (the geometry's "printed" text, or what the picture shows),
  never by its LaTeX source or macro names.
- Never put the geometry's coordinates, radii, pen widths or opacities in the text; values the
  figure prints (tick labels, numbers on it) are fine. Say where things are in words ("upper
  left", "inside", "between").
- In the geometry x grows to the right and y grows upward. State an orientation or order
  (clockwise, above, left of) only when you are certain of it; leave out what you cannot tell,
  without listing it.
- Before you answer, look at the picture again for each statement you make: the kind and style
  of each mark (filled or open, solid or dashed); every count (count twice, or say "many" when
  unsure); which part joins which and how the panels sit; every label quoted as printed, and no
  label the picture does not print; each arrow's direction and whether each curve rises or falls;
  anything drawn that you left out (an inset, a band, a second panel); the number of series and
  which legend entry matches which style; tick labels as printed, never taken for where an axis or
  the data begin and end; which side (left,
  right, above, below) things are on. Leave out a statement you cannot confirm.
- A tiny decoration (a bullet, a logo, an ornament) gets a few words and no description.
- End every part with a complete sentence. Print only the text, with no preface, heading (other
  than "Details:"), list markers or quotation marks.
`
