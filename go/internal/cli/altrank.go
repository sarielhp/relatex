package cli

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/sarielhp/clihelp"

	"github.com/sarielhp/relatex/internal/alttext"
	"github.com/sarielhp/relatex/internal/figdesc"
	"github.com/sarielhp/relatex/internal/ojson"
)

type rankRequest struct {
	output, model, figure string
	upload, html          bool
	limit, startAt        int64
}

// A blank variable must not silently widen the set of pictures sent to a
// reviewer or select a different product or service model.
func rankSelector(spec, description string, target *string) clihelp.Option {
	return valueFlag(spec, description, func(value string) error {
		if strings.TrimSpace(value) == "" {
			return errors.New("value must not be blank")
		}
		*target = value
		return nil
	})
}

func altRankSpec(root string) commandSpec {
	request := rankRequest{limit: 10, startAt: 1}
	options := []clihelp.Option{
		rankSelector("-o, --output <dir>", "Use this conversion's product directory", &request.output),
		switchFlag("--html", "Also write alt-rank.html (alt-rank-figure.html with --figure) in the output directory", func() { request.html = true }),
		rankSelector("--figure <name>", "Review only this figure key, including repeated uses", &request.figure),
		rankSelector("--model <name>", "Select the reviewer (default first alt_text.models entry)", &request.model),
		switchFlag("--allow-upload", "For this run send pictures, descriptions, captions, panel context and citing text to alt_text.endpoint (may incur charges)", func() { request.upload = true }),
		integerFlag("--start-at <n>", "Start new requests at document occurrence N (default 1). Keep earlier findings", func(value int64) { request.startAt = value }),
		integerFlag("--limit <n>", "At most N new requests, one at a time (default 10)", func(value int64) { request.limit = value }),
	}
	return commandSpec{name: "rank", description: "List figure descriptions to fix in order of reader impact",
		long: "Checks missing or stale descriptions and reuses matching local AI assessments. No network access by default.\n" +
			"With --allow-upload the configured vision model reviews the displayed figures. Findings are advisory.\n" +
			"This command never approves descriptions or changes the source, author files or export.",
		usage: Name + " alt rank [DIRECTORY] [options]", options: options, args: clihelp.MaximumNArgs(1),
		run: func(rest []string) ojson.Object { return altRank(root, rest, request) }, human: rankHuman}
}

func altRank(root string, rest []string, request rankRequest) ojson.Object {
	if len(rest) == 1 && strings.TrimSpace(rest[0]) == "" {
		fail("paper directory must not be blank")
	}
	if request.limit < 1 {
		fail("--limit must be positive")
	}
	if request.startAt < 1 {
		fail("--start-at must be positive")
	}
	place := newAltPlace(root, rest, request.output)
	read := place.document
	if request.upload {
		read = place.documentToSend
	}
	figures := figdesc.Occurrences(root, read())
	if request.startAt > 1 && request.startAt > int64(len(figures)) {
		fail(fmt.Sprintf("--start-at exceeds the %d figure occurrences in this conversion", len(figures)))
	}
	sidecar := place.sidecar()
	figures = sidecar.NameWholes(figures)
	q := rankReviewer(altTextSettings(place.settings), request)
	q.Product, q.Cache = place.output, filepath.Join(projectScratch(place.directory), "alt-rank")
	q.FigureKey = request.figure
	result := q.Rank(figures, sidecar)
	if request.figure != "" && len(result.Rows) == 0 {
		fail(fmt.Sprintf("no figure %q in this conversion", request.figure))
	}
	report := rankReport(q, result)
	if request.html {
		directory := expandPath(requireString(place.settings.Get("output")))
		if err := os.MkdirAll(directory, 0o755); err != nil {
			panic(systemCall(err))
		}
		name := "alt-rank.html"
		if request.figure != "" {
			name = "alt-rank-figure.html"
		}
		path := filepath.Join(directory, name)
		page := alttext.RankingPage(result, figures, place.output, directory, q.Model)
		if err := alttext.WritePage(path, page); err != nil {
			failRuntime("%v", err)
		}
		report = report.Set("page", path)
	}
	return report
}

func rankReviewer(settings altSettings, request rankRequest) alttext.QualityReview {
	model := strings.TrimSpace(request.model)
	if model == "" && len(settings.models) > 0 {
		model = strings.TrimSpace(settings.models[0])
	}
	review := alttext.QualityReview{Endpoint: settings.endpoint, Model: model, AllowUpload: request.upload, Limit: int(request.limit), StartAt: int(request.startAt)}
	if !request.upload {
		return review
	}
	if settings.endpoint == "" || model == "" {
		failRuntime("alt rank needs alt_text.endpoint and either alt_text.models or --model for uploads")
	}
	settings.checkKeyFile()
	cfg, err := alttext.DescribeConfigFromEnv(func(name string) string {
		switch name {
		case "RELATEX_DESCRIBER_ENDPOINT":
			return settings.endpoint
		case "RELATEX_DESCRIBER_KEY_FILE":
			return settings.keyFile
		case "LITELLM_KEY":
			return os.Getenv(name)
		default:
			return ""
		}
	}, model, "none")
	if err != nil {
		failRuntime("alt rank: %v", err)
	}
	review.Assess = alttext.VisionReviewer(&http.Client{Timeout: settings.timeout}, settings.endpoint, model, cfg.Key)
	return review
}

func rankReport(q alttext.QualityReview, result alttext.Ranking) ojson.Object {
	rows := make([]any, 0, len(result.Rows))
	counts := map[string]any{}
	for _, r := range result.Rows {
		count, _ := counts[r.Issue].(int)
		counts[r.Issue] = count + 1
		rows = append(rows, ojson.Object{{"rank", r.Rank}, {"figure", r.Key}, {"review_id", r.ReviewID}, {"placement_id", r.PlacementID}, {"position", r.Position}, {"location", r.Location},
			{"issue", r.Issue}, {"reason", r.Reason}, {"quote", r.Quote}, {"quote_location", r.QuoteLocation()}, {"action", r.Action}, {"assessment", r.Assessment},
			{"unapproved_draft", r.UnapprovedDraft()}, {"origin", r.Origin}, {"provenance", r.Provenance}, {"alt", r.Alt}, {"long", r.Long}, {"details", r.Details}, {"caption", r.Caption}, {"panel", r.Panel}})
	}
	status := "success"
	if result.Failed+result.Unsaved > 0 {
		status = "diagnostic"
	}
	return ojson.Object{{"status", status}, {"advisory", true}, {"figure_filter", result.FigureKey}, {"model", q.Model}, {"allow_upload", q.AllowUpload},
		{"attempts", result.Requests}, {"next_occurrence", result.NextOccurrence}, {"cached", result.Cached}, {"unsaved", result.Unsaved}, {"unassessed", result.Unassessed()}, {"ranked", result.Ranked},
		{"draft_occurrences", result.DraftOccurrences()}, {"counts", counts}, {"figures", rows}}
}

func rankHuman(result ojson.Object) string {
	var out strings.Builder
	rows, _ := result.Get("figures").([]any)
	if filter := toString(result.Get("figure_filter")); filter != "" {
		fmt.Fprintf(&out, "Only figure %s is included.\n", rankText(filter))
	}
	fmt.Fprintf(&out, "Figure descriptions · %v to check first · total %d\n", result.Get("ranked"), len(rows))
	if count, _ := result.Get("draft_occurrences").(int); count > 0 {
		fmt.Fprintf(&out, "Occurrences using an unapproved draft · %d. Check drafts with relatex alt review.\n", count)
	}
	if count, _ := result.Get("unassessed").(int); count > 0 {
		fmt.Fprintf(&out, "%d without a conclusive assessment. Check these separately.\n", count)
	}
	if model := toString(result.Get("model")); model != "" {
		fmt.Fprintf(&out, "Reviewer %s · new attempts %v · cached %v\n", rankText(model), result.Get("attempts"), result.Get("cached"))
	}
	out.WriteString("Advisory only. No descriptions or approvals changed.\n")
	if page := toString(result.Get("page")); page != "" {
		fmt.Fprintf(&out, "Open %s\n", rankText(page))
	}
	if result.Get("unsaved") != 0 {
		fmt.Fprintf(&out, "%v results could not be saved to the local cache.\n", result.Get("unsaved"))
	}
	if next, _ := result.Get("next_occurrence").(int); next > 0 {
		fmt.Fprintf(&out, "Request limit reached. To continue, add --start-at %d to the same command. Charges may apply.\n", next)
	}
	other := false
	for _, item := range rows {
		row, _ := item.(ojson.Object)
		if row.Get("rank") == 0 && !other {
			other = true
			out.WriteString("\nOutside the ranked list\n")
		}
		writePriority(&out, row)
	}
	counts, _ := result.Get("counts").(map[string]any)
	if counts["pending"] != nil && result.Get("allow_upload") != true {
		out.WriteString("\nAI review is optional. Use --allow-upload to send pending figures and text to the configured endpoint. Charges may apply.\n")
	}
	return out.String()
}

func writePriority(out *strings.Builder, row ojson.Object) {
	rank, _ := row.Get("rank").(int)
	if rank > 0 {
		fmt.Fprintf(out, "\n%d. ", rank)
	}
	fmt.Fprintf(out, "%s (occurrence %v) · %s", rankText(toString(row.Get("figure"))), row.Get("position"), toString(row.Get("issue")))
	if row.Get("unapproved_draft") == true {
		out.WriteString(" · unapproved draft")
	}
	if location := toString(row.Get("location")); location != "" {
		fmt.Fprintf(out, " · %s", rankText(location))
	}
	fmt.Fprintf(out, " · %s\n", row.Get("origin"))
	if panel := toString(row.Get("panel")); panel != "" {
		fmt.Fprintf(out, "  %s\n", rankText(panel))
	}
	switch row.Get("issue") {
	case "pending", "adequate", "decorative":
		return
	}
	if quote := toString(row.Get("quote")); quote != "" {
		if location := toString(row.Get("quote_location")); location != "" {
			fmt.Fprintf(out, "  Found in %s\n", rankText(location))
		}
		fmt.Fprintf(out, "  “%s”\n", rankText(quote))
	}
	fmt.Fprintf(out, "  %s\n", rankText(toString(row.Get("reason"))))
	if action := toString(row.Get("action")); action != "" {
		fmt.Fprintf(out, "  %s\n", rankText(action))
	}
}

func rankText(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf) {
			return ' '
		}
		return r
	}, s)
}
