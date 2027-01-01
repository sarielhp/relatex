package alttext

import (
	"fmt"
	"html"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/sarielhp/relatex/internal/figdesc"
	"github.com/sarielhp/relatex/internal/meaningfile"
)

// ReviewName is the review page, written in the output directory beside index.html (it is a
// tool's page, not part of the export, and the next conversion replaces it).
const ReviewName = "alt-review.html"

// Status is a figure's state in review.
type Status struct {
	Key, Label, Class string
	Entry             *figdesc.Entry
	Recovery          string
	imageURL          string
	members           []string // the pictures of a figure described as a whole
	verifiedDisplay   string
	confirmation      string
}

// States are the figures' review states, in reading order.
func States(figures []*figdesc.Figure, sidecar *figdesc.Sidecar) []Status {
	states := make([]Status, 0, len(figures))
	for _, figure := range figures {
		entry := sidecar.Entries[figure.Key]
		_, fromFile, stale := figure.ReviewText(entry)
		state := Status{Key: figure.Key, Entry: entry, imageURL: figure.File}
		switch {
		case figure.FromSource():
			state.Label, state.Class = "described in the LaTeX source (alt, artifact or \\Description)", "done"
		case figure.MixedViews():
			state.Label, state.Class = "different views share this key. Check each use in the LaTeX source", "stale"
			state.Recovery = sourceCorrection
		case !fromFile && figure.InferredDecoration():
			state.Label, state.Class = "inferred decorative mark. Use relatex alt set if it conveys information.", "done"
		case !fromFile && figure.Derived():
			state.Label, state.Class = "inferred description", "done"
			if strings.HasPrefix(figure.Alt(), "Chess diagram") {
				state.Label = "inferred chess description"
			}
			state.Label += ". You can replace it with your own text in relatex/alt.toml."
		case !fromFile && figure.FromMacro():
			state.Label, state.Class = "described in the LaTeX source (\\relatexalt; an entry of yours in relatex/alt.toml replaces it)", "done"
		case stale:
			state.Label, state.Class = staleLabel(entry, figure), "stale"
			state.Recovery = staleRecovery(entry, figure, len(figure.Uses) > 0)
		case entry != nil && entry.Decorative:
			state.Label, state.Class = "decorative", "done"
		case entry == nil || figdesc.Normalize(entry.Alt) == "":
			state.Label, state.Class = "no description", "missing"
		case entry.Provenance == figdesc.Model:
			state.Label, state.Class = "draft, not reviewed", "draft"
		case entry.Provenance == figdesc.Reviewed:
			state.Label, state.Class = "reviewed", "done"
		case entry.Provenance == figdesc.Sampled:
			state.Label, state.Class = "reviewed by AI, sampled by the author", "done"
		default:
			state.Label, state.Class = "your text", "done"
		}
		states = append(states, state)
	}
	return states
}

const sourceCorrection = "Check each use. Give each included picture its own alt text in the LaTeX source and convert again."

// Matching bytes alone cannot identify the page or crop shown to an earlier reviewer.
func staleLabel(entry *figdesc.Entry, figure *figdesc.Figure) string {
	digest, _, recordedView := strings.Cut(entry.SHA256, "#")
	reason := "recorded page or crop does not match"
	switch {
	case entry.Covers:
		reason = "description for other pictures or labels than the figure has now"
	case digest != figure.SHA256:
		reason = "description for an earlier version of the figure"
	case figure.Turns != 0 || strings.Contains(entry.SHA256, "#turn"):
		reason = "page, crop or rotation differs from the recorded view"
	case figure.Stretched() || strings.Contains(entry.SHA256, "#stretch"):
		reason = "printed in other proportions than in the recorded view"
	case !recordedView && entry.View == "" && entry.Provenance != figdesc.Author:
		reason = "original page or crop unknown"
	}
	if entry.Decorative && entry.Provenance != figdesc.Model {
		return "old decorative setting still hides the picture from screen readers"
	}
	if entry.Provenance == figdesc.Sampled {
		return reason + " (sampled approval cannot transfer to this picture)"
	}
	if incompleteEntry(entry) {
		return reason + " (alternative missing)"
	}
	if entry.Provenance == figdesc.Model {
		return reason + " (draft withheld)"
	}
	return reason + " (description retained for review)"
}

// An old decoration or sample cannot be confirmed by editing only the
// wording. A new author entry leaves the previous view and approval behind.
func staleRecovery(entry *figdesc.Entry, figure *figdesc.Figure, repeated bool) string {
	if repeated || figure.FromMacro() {
		return sourceCorrection
	}
	if entry.Decorative || entry.Provenance == figdesc.Sampled {
		return "Check the current picture. Replace the entire " + figdesc.EntryHeader(figure.Key) +
			" entry in " + figdesc.FileName + " with a new author entry. Give it alt text or mark it decorative only if it conveys no information. Convert again."
	}
	if incompleteEntry(entry) {
		return completeAndCheck(figure.Key)
	}
	return ""
}

func incompleteEntry(entry *figdesc.Entry) bool {
	return entry != nil && !entry.Decorative && figdesc.Normalize(entry.Alt) == ""
}

func completeAndCheck(key string) string {
	return "Check the current picture and any saved details. Add the missing text with relatex alt set " + key +
		" --alt \"…\" and run relatex alt review again to verify the view."
}

// ProductReviewPage links to the rendered files of the selected conversion,
// even when the review page is written outside that product. Unavailable
// pictures remain readable as text but cannot share or submit a decision.
func ProductReviewPage(figures []*figdesc.Figure, sidecar *figdesc.Sidecar, product, directory string) (string, []string) {
	return ReviewWithPriorities(figures, sidecar, product, directory, nil)
}

// ReviewWithPriorities optionally links offline findings to the matching
// forms without changing their order, eligibility or initial selections. The math meanings of the same
// conversion, when given, follow the figures in their own section, decided and saved with them.
func ReviewWithPriorities(figures []*figdesc.Figure, sidecar *figdesc.Sidecar, product, directory string, priorities *Ranking, meanings ...meaningfile.ReviewPart) (string, []string) {
	states := States(figures, sidecar)
	var missing []string
	for i, figure := range figures {
		states[i].imageURL = reviewImageURL(figure, product, directory)
		if states[i].imageURL == "" {
			missing = append(missing, figure.Key)
			continue
		}
		states[i].verifiedDisplay = figure.DisplaySHA256
		if figure.Whole() {
			for _, member := range figure.Members() {
				states[i].members = append(states[i].members, reviewImageURL(member, product, directory))
			}
		}
		if states[i].Class == "stale" {
			states[i].confirmation = figure.ViewConfirmation(states[i].Entry)
		}
	}
	return renderReview(figures, states, priorities, documentPage(product, directory), meanings...), missing
}

func reviewImageURL(figure *figdesc.Figure, product, directory string) string {
	path, ok := figure.VerifiedDisplay(product)
	if !ok {
		return ""
	}
	relative, err := filepath.Rel(directory, path)
	if err != nil {
		return ""
	}
	return (&url.URL{Path: filepath.ToSlash(relative)}).String()
}

// ReviewPage is the review page: each figure with its picture, caption, the text that cites it
// and its description, with what to do. Each figure eligible for import has its description
// in an editable field and an accept checkbox, and a button saves the ticked ones as a review file
// (ReviewFile) for relatex alt import (decision 112: a bulk review counts as review). The page is a
// local tool, not part of the export: its script only builds that file; read without scripts, it
// still shows everything, and the sidecar and relatex alt accept work as before.
func ReviewPage(figures []*figdesc.Figure, sidecar *figdesc.Sidecar) string {
	return renderReview(figures, States(figures, sidecar), nil, "")
}

func renderReview(figures []*figdesc.Figure, states []Status, priorities *Ranking, document string,
	meanings ...meaningfile.ReviewPart,
) string {
	counts := map[string]int{}
	for _, state := range states {
		counts[state.Class]++
	}
	var out strings.Builder
	title, style := reviewTitle, reviewStyle
	if len(meanings) > 0 {
		title, style = meaningsTitle, reviewStyle+meaningStyle
	}
	out.WriteString("<!DOCTYPE html>\n<html lang=\"en\"><head><meta charset=\"utf-8\">" +
		"<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">" + pageGenerator + "<title>" + title + "</title><style>" +
		style + "</style></head><body><main><h1>" + title + "</h1>\n")
	fmt.Fprintf(&out, "<p>%d figures: %d drafts to review, %d without a description, %d to check against the current figure, "+
		"%d done. Descriptions live in <code>%s</code> in the paper directory.</p>\n", len(states), counts["draft"],
		counts["missing"], counts["stale"], counts["done"], figdesc.FileName)
	writeJumpList(&out, states, counts, len(meanings))
	jumps := writeReviewPriorities(&out, figures, states, priorities)
	out.WriteString(reviewHelp)
	if len(meanings) > 0 {
		out.WriteString(meaningHelp)
	}
	// Mirror the message near both sets of controls, announce it once.
	out.WriteString(reviewControls(true))
	shared := sharedPictures(figures, states)
	for index, figure := range figures {
		writeFigure(&out, figure, states[index], shared[index], jumps[figure.Key])
	}
	writeMeanings(&out, meanings, document)
	out.WriteString(reviewControls(false))
	out.WriteString("</main><script>" + reviewScript + "</script></body></html>\n")
	return out.String()
}

// writeJumpList is the page's top: the count of each state and a link to its first figure. It jumps,
// it does not filter (a filter would need a script). A page with math meanings links to them too.
func writeJumpList(out *strings.Builder, states []Status, counts map[string]int, meanings int) {
	first := map[string]string{}
	for _, state := range states {
		if _, seen := first[state.Class]; !seen {
			first[state.Class] = state.Key
		}
	}
	links := []string{}
	for _, group := range []struct{ class, text string }{
		{"draft", "drafts to review"}, {"missing", "without a description"},
		{"stale", "to check against the current figure"}, {"done", "done"},
	} {
		if counts[group.class] > 0 {
			links = append(links, fmt.Sprintf("<a href=\"#fig-%s\">%d %s</a>",
				html.EscapeString(first[group.class]), counts[group.class], group.text))
		}
	}
	out.WriteString("<nav class=\"jump\">")
	if len(links) > 0 || meanings == 0 {
		out.WriteString("<p><strong>Jump to the first figure in each state:</strong> " + strings.Join(links, " · ") + "</p>")
	}
	if meanings > 0 {
		fmt.Fprintf(out, "<p><a href=\"#math-meanings\">Go to the %d math meanings</a></p>", meanings)
	}
	out.WriteString("</nav>\n")
}

// sharedPicture says that a figure is another name for a picture shown above: Same is that key and
// Keys the names one decision on its form covers (import takes a decision per key).
type sharedPicture struct {
	Same string
	Keys []string
}

// sharedPictures gives one decision form to the pictures included under several names: the later
// names point at it, and its form writes a decision for each of them.
func sharedPictures(figures []*figdesc.Figure, states []Status) []sharedPicture {
	pictures := make([]sharedPicture, len(figures))
	first := map[string]int{}
	for index, figure := range figures {
		identity := figure.Identity()
		if identity == "" || len(figure.Uses) > 0 || !editable(figure, states[index]) {
			continue
		}
		previous, seen := first[identity]
		if !seen {
			first[identity] = index
			pictures[index].Keys = []string{figure.Key}
			continue
		}
		other := figures[previous]
		if states[index].verifiedDisplay != states[previous].verifiedDisplay ||
			figure.Caption != other.Caption || figure.Context != other.Context || figure.Panel != other.Panel ||
			figure.Turns != other.Turns || states[index].Label != states[previous].Label ||
			shown(figure, states[index]) != shown(figures[previous], states[previous]) || states[index].Class != states[previous].Class {
			continue // another name shows another text or is in another state: it keeps its own form
		}
		pictures[index].Same = figures[previous].Key
		pictures[previous].Keys = append(pictures[previous].Keys, figure.Key)
	}
	return pictures
}

// shown is the description the page shows for a figure, from the sidecar or the LaTeX source.
func shown(figure *figdesc.Figure, state Status) Description {
	if figure.UsesSourceText(state.Entry) {
		return Description{Alt: figure.Alt(), Long: figure.Long(), Details: figure.Details()}
	}
	if state.Entry == nil {
		return Description{}
	}
	return Description{Alt: figdesc.Normalize(state.Entry.Alt), Long: figdesc.Normalize(state.Entry.Long),
		Details: figdesc.Normalize(state.Entry.Details)}
}

// writeMembers shows the pictures of a figure described as a whole, in their order; the first one has the text, as in the exports.
func writeMembers(out *strings.Builder, members []string, alt string) {
	fmt.Fprintf(out, "<p>One description for the %d pictures of this figure:</p>\n<div>\n", len(members))
	for index, member := range members {
		if index > 0 {
			alt = ""
		}
		fmt.Fprintf(out, "<img src=\"%s\" alt=\"%s\" style=\"display:inline-block;height:6rem;width:auto\" loading=\"lazy\" decoding=\"async\">\n",
			html.EscapeString(member), html.EscapeString(alt))
	}
	out.WriteString("</div>\n")
}

func writeFigure(out *strings.Builder, figure *figdesc.Figure, state Status, shared sharedPicture, jumps reviewJumps) {
	key := html.EscapeString(figure.Key)
	text := shown(figure, state)
	fmt.Fprintf(out, "<section class=\"figure %s\" id=\"fig-%s\" data-review-id=\"%s\" tabindex=\"-1\" aria-labelledby=\"heading-%s\"><h2 id=\"heading-%s\">%s <span class=\"badge\">%s</span></h2>\n",
		state.Class, key, ReviewID(figure, state.Entry), key, key, key, html.EscapeString(state.Label))
	if len(state.members) > 0 {
		writeMembers(out, state.members, shown(figure, state).Alt)
	} else if state.imageURL == "" {
		out.WriteString("<p class=\"do\">Picture missing or different from the export. Convert again and reopen a new review page before deciding.</p>\n")
	} else {
		alt := text.Alt
		if state.Class == "stale" {
			alt = "Current figure " + figure.Key + ". The description below needs verification."
		}
		fmt.Fprintf(out, "<img src=\"%s\" alt=\"%s\" loading=\"lazy\" decoding=\"async\">\n", html.EscapeString(state.imageURL), html.EscapeString(alt))
	}
	out.WriteString("<dl>")
	writeTerm(out, "Caption", figure.Caption)
	if panel := panelLabel(figure.Panel); panel != "" {
		writeTerm(out, "Panel", panel)
	}
	writeTerm(out, "Cited in", figure.Context)
	writeTerm(out, "Description", text.Alt)
	// A short description (decisions 110, 125), shown when there is one or the figure may need one,
	// and its details when there are some.
	complexity := figure.Complexity()
	if text.Long != "" || complexity.Complex() {
		writeTerm(out, "Short description", text.Long)
	}
	if text.Details != "" {
		writeTerm(out, "Details", text.Details)
	}
	if state.Entry != nil && state.Entry.Model != "" && !figure.UsesSourceText(state.Entry) {
		writeTerm(out, "Drafted by", state.Entry.Model+" on "+state.Entry.Drafted+restedOn(state.Entry.RestedOn))
	}
	out.WriteString("</dl>\n")
	writePlacements(out, figure, state.Entry, jumps)
	if state.imageURL == "" {
		jumps.finish(out)
		return
	}
	switch {
	case shared.Same != "":
		fmt.Fprintf(out, "<p class=\"same\">Same picture as <a href=\"#fig-%s\">%s</a>: one decision there covers this figure too.</p>\n",
			html.EscapeString(shared.Same), html.EscapeString(shared.Same))
	case editable(figure, state):
		writeDecision(out, figure, text, shared.Keys)
	}
	fields, _, _ := figure.ReviewText(state.Entry)
	if text.Long == "" && complexity.Complex() && state.Class != "missing" && state.Recovery == "" && !fields.Decorative {
		fmt.Fprintf(out, "<p class=\"do\">This figure looks complex (%s): consider a short description, "+
			"<code>relatex alt set %s --long \"…\"</code> (or <code>\\Description[short]{long}</code> in an acmart figure)</p>\n",
			html.EscapeString(complexity.String()), key)
	}
	header := html.EscapeString(figdesc.EntryHeader(figure.Key))
	switch state.Class {
	case "draft":
		fmt.Fprintf(out, "<p class=\"do\">Correct the text under <code>%s</code> if needed, then accept it: "+
			"<code>relatex alt accept %s</code></p>\n", header, key)
	case "missing":
		fmt.Fprintf(out, "<p class=\"do\">Write <code>%s</code> with <code>alt = \"…\"</code>, or draft one: "+
			"<code>relatex alt draft</code></p>\n", header)
	case "stale":
		if state.confirmation != "" {
			out.WriteString("<p class=\"do\">Check the full description against this picture, including its page, crop and rotation. " +
				"If it needs corrections, use <code>relatex alt set</code> and generate a new review page. " +
				"If it is accurate, confirm this figure alone in the paper directory using the same product " +
				"(<code>--output DIR</code> if specified). This records your review and makes the description available on the next conversion.</p>\n")
			fmt.Fprintf(out, "<p><code>relatex alt review --confirm-view %s</code></p>\n", state.confirmation)
		}
		switch {
		case state.Recovery != "":
			fmt.Fprintf(out, "<p class=\"do\">%s</p>\n", html.EscapeString(state.Recovery))
		case state.Entry.Provenance == figdesc.Model:
			out.WriteString("<p class=\"do\">Compare the draft with the displayed page, crop and rotation. " +
				"To replace the draft, run <code>relatex alt draft</code> and review the new text.</p>\n")
		default:
			out.WriteString("<p class=\"do\">Check the description against the displayed page and crop. " +
				"Correct any differences with <code>relatex alt set</code>.</p>\n")
		}
	}
	jumps.finish(out)
}

func writePlacements(out *strings.Builder, figure *figdesc.Figure, entry *figdesc.Entry, jumps reviewJumps) {
	uses := PlacementDescriptions(figure, entry)
	if len(uses) == 0 {
		return
	}
	fmt.Fprintf(out, "<details><summary>Check all %d uses of %s</summary><ol>", len(uses), html.EscapeString(figure.Key))
	for i, use := range uses {
		if position := jumps.placement(i + 1); position > 0 {
			fmt.Fprintf(out, `<li id="placement-%d" tabindex="-1">%s</li>`, position, html.EscapeString(use))
		} else {
			fmt.Fprintf(out, "<li>%s</li>", html.EscapeString(use))
		}
	}
	out.WriteString("</ol></details>\n")
}

// PlacementDescriptions tells authors which other appearances of a
// repeated picture can change with this decision.
func PlacementDescriptions(group *figdesc.Figure, entry *figdesc.Entry) []string {
	var rows []string
	for _, use := range group.Uses {
		rows = append(rows, placementDescription(group, use, entry))
	}
	return rows
}

func placementDescription(group, use *figdesc.Figure, entry *figdesc.Entry) string {
	fields, saved, stale := use.ReviewText(entry)
	label := "Uses the shared description."
	switch {
	case use.FromSource():
		label = "Keeps its source description."
		if use.Alt() == "" {
			label = "Marked decorative in the source."
		}
	case !samePlacementView(group, use):
		label = "Different page, crop, rotation or file. Check this use separately in the source."
	case stale:
		label = staleLabel(entry, use)
	case saved && fields.Decorative:
		label = "Marked decorative in the descriptions file."
	case saved && fields.Provenance == figdesc.Model:
		label = "Uses the shared unapproved draft."
	case saved:
		label = "Uses the shared description. Saved alternative follows."
	case use.InferredDecoration():
		label = "Inferred decorative mark. A shared description can replace this decision."
	case use.Derived():
		label = "A reviewed or author description can replace this inferred text."
	case use.FromMacro():
		label = "A reviewed or author description can replace this source text."
	}
	parts := []string{label}
	if len(use.Places) > 0 {
		parts = append(parts, fmt.Sprintf("%s:%d", use.Places[0].File, use.Places[0].Line))
	}
	for _, text := range []string{use.Caption, panelLabel(use.Panel), use.Context} {
		if text != "" {
			parts = append(parts, text)
		}
	}
	// Name the saved alternative at each use without repeating shared
	// supplemental fields. A protected use needs its own complete text.
	if fields.Alt != "" {
		parts = append(parts, fields.Alt)
	}
	if !saved && fields.Long != "" {
		parts = append(parts, fields.Long)
		if fields.Details != "" {
			parts = append(parts, fields.Details)
		}
	}
	return strings.Join(parts, " · ")
}

// restedOn says what a draft was made from (decision 123), for the "Drafted by" line; nothing for a
// draft from before it was recorded.
func restedOn(source string) string {
	labels := map[string]string{RestedIpe: "the figure's Ipe source", RestedTrace: "a trace of the figure's PDF",
		RestedBitmap: "the picture (the PDF holds one bitmap)",
		RestedOCR:    "the picture and the text OCR read in it", RestedImage: "the picture only"}
	if label, ok := labels[source]; ok {
		return ", from " + label + " (rested_on = " + source + ")"
	}
	return ""
}

func writeTerm(out *strings.Builder, term, text string) {
	if strings.TrimSpace(text) == "" {
		text = "(none)"
	}
	out.WriteString("<dt>" + term + "</dt><dd dir=\"auto\">" + html.EscapeString(text) + "</dd>")
}

const reviewHelp = `<details><summary>How to review</summary><p>Read each draft against the figure, its caption
and the text that cites it. A good description says what a reader who cannot see the figure needs
in order to follow the argument, in words that can be read aloud, without repeating the caption.
On this page: correct the text in the field where it is wrong and tick <em>Accept</em> (editing ticks it
for you), then <em>Save the review file</em> and run <code>relatex alt import ` + ReviewFile + `</code>
(with the path your browser saved it to) in the paper directory. A draft you accepted as shown becomes
reviewed, a text you edited or wrote becomes yours; figures you did not tick stay as they are. Without
the page: correct the <code>alt</code> text in the file, then run <code>relatex alt accept NAME</code>
(or <code>--all</code> once you have read them all). Either way relatex never replaces your text again.
Convert again to carry the descriptions into the page, the EPUB and the tagged PDF.</p></details>
`

const reviewStyle = `:root{color-scheme:light dark;--fg:#1b1b1b;--bg:#fff;--muted:#555;--line:#ccc;--control:#767676;--draft:#8a4b00;--done:#1d6b2f;--stale:#a01d1d}
@media (prefers-color-scheme:dark){:root{--fg:#e8e8e8;--bg:#161616;--muted:#aaa;--line:#444;--control:#8a8a8a;--draft:#f0b45c;--done:#7fd18f;--stale:#ff8a8a}}
body{overflow-wrap:anywhere;margin:0;background:var(--bg);color:var(--fg);font:16px/1.5 system-ui,sans-serif}
main{max-width:60rem;margin:0 auto;padding:1rem}
section.figure{border-top:1px solid var(--line);padding:1rem 0}
img{max-width:100%;max-height:24rem;background:#fff;border:1px solid var(--line)}
dt{font-weight:600;margin-top:.5rem}dd{margin:0 0 0 1rem;color:var(--muted)}
.badge{font-size:.8rem;font-weight:600;border:1px solid currentColor;border-radius:.3rem;padding:0 .4rem}
.draft .badge{color:var(--draft)}.done .badge{color:var(--done)}.stale .badge,.missing .badge{color:var(--stale)}
code{font-size:.9em}.do{font-weight:500}
fieldset{min-inline-size:0;border:1px solid var(--line);margin:.75rem 0}fieldset label{display:block;margin-top:.4rem}fieldset p label{display:inline}
textarea{width:100%;box-sizing:border-box;font:inherit;color:var(--fg);background:var(--bg);border:1px solid var(--control)}
.error{font-weight:600;color:var(--stale)}
textarea[aria-invalid]{border:2px solid var(--stale)}
.controls{background:var(--bg);padding:.5rem 0;border-bottom:1px solid var(--line)}
@media (min-height:32rem) and (min-width:48rem){.controls{position:sticky;top:0}html{scroll-padding-top:6rem}}
.jump a{margin-right:.75rem}.same{font-weight:500}
button{font:inherit}:focus-visible{outline:2px solid currentColor;outline-offset:2px}`
