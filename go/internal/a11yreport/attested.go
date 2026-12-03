package a11yreport

import (
	"fmt"
	"html"
	"strings"
)

// attestedCaptions are the captions naming colours that the author attested in relatex/hints.json
// or a "%% relatex colour_captions:" source comment (decisions 188, 122), from the use_of_color row
// of accessibility.json.
func attestedCaptions(web *WebReport) []AttestedCaption {
	if web == nil {
		return nil
	}
	captions := []AttestedCaption{}
	for _, row := range web.Structural {
		if row.Check != "use_of_color" {
			continue
		}
		captions = append(captions, row.Attested...)
	}
	return captions
}

// writeAttested says which captions that name colours the claim rests on the author's word for, and
// which on AI judges whose verdicts the author checked by a random sample (decision 202): they are
// listed, not gaps, and an edit to the caption voids the attestation.
func writeAttested(out *strings.Builder, web *WebReport) {
	own, sampled := []AttestedCaption{}, []AttestedCaption{}
	for _, caption := range attestedCaptions(web) {
		if caption.Kind == "sampled" {
			sampled = append(sampled, caption)
		} else {
			own = append(own, caption)
		}
	}
	if len(own) > 0 {
		out.WriteString("<h2>Captions attested by the author</h2>\n<p>These captions name colours. The author attested " +
			"in <code>relatex/hints.json</code> (<code>colour_captions</code>) or a <code>%% relatex colour_captions:</code> " +
			"source comment that each figure also says it by other means " +
			"(line styles, markers, labels), so the check lists them and counts no gap; relatex did not verify it. Changing a " +
			"caption's text voids its attestation.</p>\n")
		writeCaptionList(out, own)
	}
	if len(sampled) > 0 {
		out.WriteString("<h2>Captions reviewed by AI, sampled by the author</h2>\n<p>These captions name colours. Two AI " +
			"judges found that each figure also says it by other means, and the author closed them after checking a clean " +
			"random sample of such verdicts (<code>colour_captions</code>, kind <code>sampled</code>): the author did not " +
			"look at each one, and relatex did not verify it. Changing a caption's text voids it.</p>\n")
		writeCaptionList(out, sampled)
	}
}

func writeCaptionList(out *strings.Builder, captions []AttestedCaption) {
	out.WriteString("<ul class=\"items\">\n")
	for _, caption := range captions {
		where := ""
		if caption.File != "" {
			where = fmt.Sprintf(" <code class=\"location\">%s:%s</code>", html.EscapeString(caption.File), caption.Line)
		}
		fmt.Fprintf(out, "<li><code>%s</code>%s %s</li>\n", html.EscapeString(caption.Key), where,
			html.EscapeString(caption.Text))
	}
	out.WriteString("</ul>\n")
}
