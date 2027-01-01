package papersource

import (
	"slices"

	"github.com/sarielhp/relatex/internal/frontmatter"
	"github.com/sarielhp/relatex/internal/frontpage"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/stylemodel"
	"github.com/sarielhp/relatex/internal/textstyle"
)

type frontRecord struct {
	frontpage.Frontmatter
	// unboundEmails are the printed addresses of no author, which are links too.
	unboundEmails []string
}

func buildMarkedFrontRecord(records []map[string]any, sha, title, mainPath string, authors []frontmatter.FrontAuthor) (*frontRecord, int, error) {
	rows, unowned, err := readPageDecorations(records, sha)
	if err != nil {
		return nil, 0, err
	}
	front := &frontRecord{Frontmatter: frontpage.Frontmatter{
		Status: "source_bound", Language: frontpage.DefaultLanguage, Title: title,
		Source: frontpage.SourceRef{Path: mainPath, SHA256: sha}, Decorations: rows,
		Authors: append([]frontmatter.FrontAuthor{}, authors...),
	}}
	return front, unowned, nil
}

func (f *frontRecord) clone() frontRecord {
	cloned := *f
	cloned.Authors = slices.Clone(f.Authors)
	for i := range cloned.Authors {
		cloned.Authors[i].Emails = slices.Clone(cloned.Authors[i].Emails)
		cloned.Authors[i].Affiliations = slices.Clone(cloned.Authors[i].Affiliations)
	}
	return cloned
}

func (f *frontRecord) input() frontmatter.FrontInput {
	input := frontmatter.FrontInput{Title: f.Title, Authors: slices.Clone(f.Authors)}
	if f.RoleFields != nil {
		input.RoleFields = f.RoleFields.Fields
	}
	return input
}

func (f *frontRecord) summary() FrontSummary {
	return FrontSummary{Title: f.Title, Authors: f.Authors, AbstractBlocks: f.AbstractBlocks, HasAbstractBlocks: f.HasAbstractBlocks}
}

func (f *frontRecord) relink(root string, document *paperdoc.Document) error {
	declarations, err := frontpage.EmailDeclarationsTyped(append(slices.Clone(f.Authors), frontmatter.FrontAuthor{Emails: f.unboundEmails}))
	if err != nil {
		return err
	}
	links, err := document.ProjectFrontpageLinks(root, declarations)
	if err != nil {
		return err
	}
	f.Links = links
	return nil
}

func (f *frontRecord) applyNoteEmails(roles frontmatter.StreamData) (bool, []string, []string) {
	input := f.input()
	added, unbound, declared := frontmatter.NoteEmailsDeclaringTyped(roles, &input)
	if added {
		f.Authors = input.Authors
	}
	return added, unbound, declared
}

func setDocumentFrontmatter(document *paperdoc.Document, front *frontRecord) {
	document.Frontmatter = &front.Frontmatter
	deleteDocumentExtra(document, "frontmatter")
}

func keepPageDecorations(records []map[string]any, document *paperdoc.Document) error {
	rows, _, err := readPageDecorations(records, document.Identity.InputSHA256)
	if err != nil || len(rows) == 0 {
		return err
	}
	return document.KeepPageDecorations(rows)
}

func readPageDecorations(records []map[string]any, sha string) ([]frontpage.Decoration, int, error) {
	evidence, err := frontpage.DecodeDecorationEvidence(records)
	if err != nil {
		return nil, 0, err
	}
	return frontpage.ReadDecorations(evidence, sha, func() (frontpage.TypedStyles, error) {
		return readDecorationCatalog(records)
	})
}

type decorationCatalog map[int64]stylemodel.Style

func readDecorationCatalog(records []map[string]any) (frontpage.TypedStyles, error) {
	catalog, err := textstyle.DecodeCatalog(records)
	if err != nil {
		return nil, err
	}
	return decorationCatalog(catalog), nil
}

func (c decorationCatalog) Has(font int64) bool {
	_, has := c[font]
	return has
}

func (c decorationCatalog) RunsTyped(items []frontpage.StyleItem) ([]frontpage.DecorationRun, error) {
	flows := make([]textstyle.FlowItem, len(items))
	for i, item := range items {
		flows[i] = textstyle.FlowItem{Text: item.Text, Space: item.Space, StyleID: item.StyleID, HasStyle: item.HasStyle}
	}
	runs, err := textstyle.MergeTextRuns(flows, c, false)
	if err != nil {
		return nil, err
	}
	out := make([]frontpage.DecorationRun, len(runs))
	for i, run := range runs {
		out[i] = frontpage.DecorationRun{Text: run.Text, Style: run.Style, HasStyle: run.Style != nil}
	}
	return out, nil
}
