package alttext

import (
	"fmt"
	"html"
	"strings"

	"github.com/sarielhp/relatex/internal/figdesc"
)

// RankingPage presents the same occurrences as the terminal report. Jump
// targets use document positions, even when figure keys repeat or contain #.
func RankingPage(result Ranking, figures []*figdesc.Figure, product, directory, model string) string {
	var out strings.Builder
	out.WriteString(`<!DOCTYPE html>
<html lang="en"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
` + pageGenerator + `
<title>` + rankingTitle + `</title><style>` + reviewStyle + rankStyle + `</style></head>
<body><main><h1>Figure description priorities</h1>`)
	if result.FigureKey != "" {
		fmt.Fprintf(&out, `<p>Only figure <bdi>%s</bdi> is included.</p>`, html.EscapeString(result.FigureKey))
	}
	fmt.Fprintf(&out, `<p>%d occurrences in this report. <strong>%d to check first.</strong> No text or approvals changed.</p>`, len(result.Rows), result.Ranked)
	if count := result.DraftOccurrences(); count > 0 {
		fmt.Fprintf(&out, "<p><strong>Occurrences using an unapproved draft · %d.</strong> Even drafts rated adequate need your review.</p>", count)
	}
	if model != "" {
		fmt.Fprintf(&out, `<p>Reviewer <bdi>%s</bdi> · new attempts %d · cached %d</p>`, html.EscapeString(model), result.Requests, result.Cached)
	}
	out.WriteString(`<p>Check AI suggestions against the picture and its purpose. Edit the source or use <code>relatex alt review</code> to review drafts. Regenerate this page after changes.</p>`)
	if result.Unsaved > 0 {
		fmt.Fprintf(&out, "<p><strong>Results missing from the local cache · %d.</strong> Keep this report. A new online review may incur charges again.</p>", result.Unsaved)
	}
	if result.NextOccurrence > 0 {
		fmt.Fprintf(&out, `<p>Request limit reached. To continue, add <code>--start-at %d</code> to the same command. Charges may apply.</p>`, result.NextOccurrence)
	}
	writeRankIndex(&out, result)
	for i, row := range result.Rows {
		if i == 0 && result.Ranked > 0 {
			out.WriteString("<h2>Review these first</h2>")
		}
		if i == result.Ranked {
			out.WriteString(`<h2 id="other" tabindex="-1">Outside the ranked list</h2>`)
		}
		f := figures[row.Position-1]
		writeRankItem(&out, row, reviewImageURL(f, product, directory))
	}
	if result.Unassessed() > 0 {
		out.WriteString(`<p><a href="#priorities">Back to priority list</a></p>`)
	}
	out.WriteString("</main></body></html>\n")
	return out.String()
}

func writeRankIndex(out *strings.Builder, result Ranking) {
	out.WriteString(`<nav aria-labelledby="priorities"><h2 id="priorities" tabindex="-1">Priority list</h2>`)
	if result.Ranked == 0 {
		out.WriteString("<p>No ranked findings.</p>")
	} else {
		out.WriteString("<ol>")
		for _, row := range result.Rows[:result.Ranked] {
			fmt.Fprintf(out, `<li><a id="priority-%d" href="#item-%d"><bdi>%s</bdi> · occurrence %d · %s</a></li>`,
				row.Position, row.Position, html.EscapeString(row.Key), row.Position, html.EscapeString(row.Issue))
		}
		out.WriteString("</ol>")
	}
	if count := result.Unassessed(); count > 0 {
		fmt.Fprintf(out, "<details><summary>Without a conclusive assessment (%d)</summary><ul>", count)
		for _, row := range result.Rows {
			if row.Inconclusive() {
				fmt.Fprintf(out, `<li><a id="check-%d" href="#item-%d"><bdi>%s</bdi> · occurrence %d · %s</a></li>`,
					row.Position, row.Position, html.EscapeString(row.Key), row.Position, html.EscapeString(row.Issue))
			}
		}
		out.WriteString("</ul></details>")
	}
	writeAdequateDrafts(out, result)
	if len(result.Rows) > result.Ranked {
		fmt.Fprintf(out, `<p><a href="#other">Outside the ranked list (%d)</a></p>`, len(result.Rows)-result.Ranked)
	}
	out.WriteString("</nav>")
}

// Other drafts already have a link in the priority or inconclusive list.
func writeAdequateDrafts(out *strings.Builder, result Ranking) {
	var links strings.Builder
	for _, row := range result.Rows {
		if row.Issue == "adequate" && row.UnapprovedDraft() {
			fmt.Fprintf(&links, `<li><a id="draft-%d" href="#item-%d"><bdi>%s</bdi> · occurrence %d · unapproved draft</a></li>`,
				row.Position, row.Position, html.EscapeString(row.Key), row.Position)
		}
	}
	if links.Len() > 0 {
		out.WriteString("<details><summary>Drafts rated adequate that still need review</summary><ul>" + links.String() + "</ul></details>")
	}
}

func writeReviewQuote(out *strings.Builder, row Priority) {
	if row.Quote == "" {
		return
	}
	if location := row.QuoteLocation(); location != "" {
		fmt.Fprintf(out, "<p>Found in %s</p>", html.EscapeString(location))
	}
	fmt.Fprintf(out, `<blockquote dir="auto">%s</blockquote>`, html.EscapeString(row.Quote))
}

func writeRankItem(out *strings.Builder, row Priority, imageURL string) {
	out.WriteString(`<section class="figure">`)
	fmt.Fprintf(out, `<h3 id="item-%d" tabindex="-1">`, row.Position)
	if row.Rank > 0 {
		fmt.Fprintf(out, "Priority %d · ", row.Rank)
	}
	fmt.Fprintf(out, `<bdi>%s</bdi> · occurrence %d · %s`, html.EscapeString(row.Key), row.Position, html.EscapeString(row.Issue))
	if row.UnapprovedDraft() {
		out.WriteString(" · unapproved draft")
	}
	out.WriteString("</h3>")
	if row.Assessment == "new" || row.Assessment == "cached" {
		out.WriteString("<p><strong>AI assessment</strong></p>")
	}
	writeReviewQuote(out, row)
	fmt.Fprintf(out, `<p dir="auto">%s</p>`, html.EscapeString(row.Reason))
	if row.Action != "" {
		fmt.Fprintf(out, `<p dir="auto"><strong>%s</strong></p>`, html.EscapeString(row.Action))
	}
	if imageURL == "" {
		out.WriteString("<p>Picture unavailable. Convert again to check the display file.</p>")
	} else {
		// The full text under review follows in the reading order.
		fmt.Fprintf(out, `<img src="%s" alt="" loading="lazy" decoding="async">`, html.EscapeString(imageURL))
	}
	out.WriteString("<dl>")
	writeTerm(out, "Text from", row.Origin)
	for _, field := range [][2]string{{"Source location", row.Location}, {"Caption", row.Caption}, {"Panel", row.Panel}, {"Alternative under review", row.Alt},
		{"Short description", row.Long}, {"Details", row.Details}} {
		if field[1] != "" {
			writeTerm(out, field[0], field[1])
		}
	}
	switch {
	case row.Rank > 0:
		fmt.Fprintf(out, `</dl><p><a href="#priority-%d">Back to priority list · item %d</a></p></section>`, row.Position, row.Rank)
	case row.Inconclusive():
		fmt.Fprintf(out, `</dl><p><a href="#check-%d">Back to unassessed figures · occurrence %d</a></p></section>`, row.Position, row.Position)
	case row.UnapprovedDraft():
		fmt.Fprintf(out, `</dl><p><a href="#draft-%d">Back to unapproved drafts · occurrence %d</a></p></section>`, row.Position, row.Position)
	default:
		out.WriteString(`</dl><p><a href="#priorities">Back to priority list</a></p></section>`)
	}
}

const rankStyle = `
img{box-sizing:border-box}
:target{outline:2px solid currentColor;outline-offset:.2rem}
h2,h3{scroll-margin-top:1rem}
li a{display:inline-block;padding-block:.3rem}
summary{padding-block:.4rem;cursor:pointer}
blockquote{border-inline-start:.25rem solid currentColor;margin-inline:0;padding-inline:1rem}
dd{unicode-bidi:plaintext}
`
