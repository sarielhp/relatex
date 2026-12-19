package alttext

import (
	"fmt"
	"html"
	"net/url"
	"strings"

	"github.com/sarielhp/relatex/internal/figdesc"
)

// A priority can point at the main form or a specific use of the shared
// description. Never guess a target from a filename or the wording alone.
type reviewJump struct {
	position int
	use      int // one-based within the disclosure, zero for the main form
}

type reviewJumps []reviewJump

func (jumps reviewJumps) placement(use int) int {
	for _, jump := range jumps {
		if jump.use == use {
			return jump.position
		}
	}
	return 0
}

func (jumps reviewJumps) finish(out *strings.Builder) {
	for _, jump := range jumps {
		fmt.Fprintf(out, `<p><a href="#finding-%d">Back to priorities · occurrence %d</a></p>`, jump.position, jump.position)
	}
	out.WriteString("</section>\n")
}

func writeReviewPriorities(out *strings.Builder, figures []*figdesc.Figure, states []Status, result *Ranking) map[string]reviewJumps {
	if result == nil {
		return nil
	}
	jumps := map[string]reviewJumps{}
	forms, uses := reviewTargets(figures, states)
	out.WriteString(`<section id="review-priorities" aria-labelledby="review-first"><h2 id="review-first">Check these first</h2>`)
	fmt.Fprintf(out, `<p>Findings · %d. Cached AI assessments · %d.`, result.Ranked, result.Cached)
	if result.Cached > 0 && result.Model != "" {
		fmt.Fprintf(out, ` Reviewer · <bdi>%s</bdi>.`, html.EscapeString(result.Model))
	}
	out.WriteString(" Check suggestions against the picture before editing.</p>")
	var other, drafts strings.Builder
	unassessed, adequate := 0, 0
	if result.Ranked > 0 {
		out.WriteString("<ol>")
	}
	for _, row := range result.Rows {
		list := out
		switch {
		case row.Inconclusive():
			unassessed++
			list = &other
		case row.Issue == "adequate" && row.UnapprovedDraft():
			adequate++
			list = &drafts
		case row.Rank == 0:
			continue
		}
		jump := reviewJump{position: row.Position}
		form := forms[row.Key]
		link := ""
		switch {
		case form != "" && row.ReviewID == form:
			link = (&url.URL{Fragment: "fig-" + row.Key}).String()
		case form != "" && row.PlacementID == form+":"+row.ReviewID && uses[row.PlacementID] > 0:
			jump.use = uses[row.PlacementID]
			link = fmt.Sprintf("#placement-%d", row.Position)
		}
		if link != "" {
			jumps[row.Key] = append(jumps[row.Key], jump)
		}
		writeReviewFinding(list, row, link, jump.use > 0)
	}
	if result.Ranked > 0 {
		out.WriteString("</ol>")
	}
	if unassessed > 0 {
		fmt.Fprintf(out, "<details><summary>Without a conclusive assessment (%d)</summary><ul>", unassessed)
		out.WriteString(other.String())
		out.WriteString("</ul></details>")
	}
	if adequate > 0 {
		fmt.Fprintf(out, "<details><summary>Drafts rated adequate that still need review (%d)</summary><ul>%s</ul></details>", adequate, drafts.String())
	}
	out.WriteString("</section>\n")
	return jumps
}

func reviewTargets(figures []*figdesc.Figure, states []Status) (map[string]string, map[string]int) {
	forms := map[string]string{}
	uses := map[string]int{}
	for i, f := range figures {
		forms[f.Key] = ReviewID(f, states[i].Entry)
		for use, id := range PlacementIDs(f, states[i].Entry) {
			if id != "" {
				uses[id] = use + 1
			}
		}
	}
	return forms, uses
}

func writeReviewFinding(out *strings.Builder, row Priority, link string, shared bool) {
	title := fmt.Sprintf(`<bdi>%s</bdi> · occurrence %d · %s`, html.EscapeString(row.Key), row.Position, html.EscapeString(row.Issue))
	if row.UnapprovedDraft() {
		title += " · unapproved draft"
	}
	if shared {
		title += " · check this use of the shared description"
	}
	out.WriteString("<li>")
	if link != "" {
		fmt.Fprintf(out, `<a href="%s" id="finding-%d">%s</a>`, html.EscapeString(link), row.Position, title)
	} else {
		fmt.Fprintf(out, "<strong>%s</strong> · check this use in the source", title)
	}
	if row.Location != "" {
		fmt.Fprintf(out, " · <bdi>%s</bdi>", html.EscapeString(row.Location))
	}
	if row.Panel != "" {
		fmt.Fprintf(out, `<p dir="auto">%s</p>`, html.EscapeString(row.Panel))
	}
	if row.Assessment == "cached" {
		out.WriteString(" · Cached AI review")
	}
	writeReviewQuote(out, row)
	fmt.Fprintf(out, `<p dir="auto">%s %s</p></li>`, html.EscapeString(row.Reason), html.EscapeString(row.Action))
}
