package reading

import (
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/evidence"
	"github.com/sarielhp/relatex/internal/fold"
)

// pageSelector is the \@setref selector of \pageref: the label's page, not its number;
// namedPageSelector records hyperref's \autopageref, which prints the page after its name ("page 7").
const (
	pageSelector      = `\@secondoffive`
	namedPageSelector = `\autopageref`
)

// PrintedPagesTyped maps each shipped page (its physical index) to its printed number: the number the
// collector saw the page print (its page_number printed fact, \thepage typeset as the page ships,
// collector step 7) where the stream carries one, else \thepage expanded as \label writes it
// (legacyPrintedPages, the frozen legacy reading, for streams without printed-0.1). A stream
// without page records (type number), or with a page recorded twice or malformed, proves no printed
// page: page references stay unverified. Where both readings exist and differ, the printed one
// is used and PageShadow reports the disagreement (collector.printed_page_number).
func PrintedPagesTyped(records []PageNumberRecord, observed map[string]evidence.Printed) map[int64]string {
	pages := legacyPrintedPagesTyped(records)
	if pages == nil {
		return nil
	}
	for key, printed := range observed {
		page, err := strconv.ParseInt(key, 10, 64)
		if _, shipped := pages[page]; err == nil && shipped {
			pages[page] = printed.Text
		}
	}
	return pages
}

// legacyPrintedPagesTyped is the page numbers as \label writes them (the collector's page records
// of type number), frozen: the reading of streams without printed-0.1.
func legacyPrintedPagesTyped(records []PageNumberRecord) map[int64]string {
	pages := map[int64]string{}
	for _, record := range records {
		if _, seen := pages[record.Page]; !record.IsPage || !record.IsText || seen || record.Page < 1 {
			return nil
		}
		pages[record.Page] = record.Printed
	}
	return pages
}

// resolvePageReference: \pageref prints the page its label was set on. The use links to the
// label's element, as other references do, when its printed text is the printed number of a
// page that element is set on; an unknown page or another number is a diagnostic, and the use
// prints as unlinked text. \autopageref prints the page as the last word of its text.
func (e *Evidence) resolvePageReference(targets map[any]*Target, span *Span, named bool) {
	target := targets[span.Target]
	if target == nil || target.Kind == "document_page_total" {
		e.diagnostics = append(e.diagnostics, &Diagnostic{Code: "unresolved_reference_use", Reference: span.ID, Target: span.Target})
		return
	}
	printed := stripSpace(fold.SqueezeSpace(span.Text, " "))
	pages := e.targetPages(target)
	if !printsPage(printed, pages, named) {
		e.diagnostics = append(e.diagnostics, &Diagnostic{
			Code: "unverified_page_reference", Reference: span.ID, Target: span.Target,
			Printed: printed, HasPrint: true, Pages: pages,
		})
		return
	}
	span.TargetBlock, span.HasTargetBlock = target.Block, true
	if target.HasRow && truthy(target.Row) {
		span.TargetRow, span.HasTargetRow = target.Row, true
	}
}

// printsPage: the printed text is one of the pages, alone or, for a named use, as its last word.
func printsPage(printed string, pages []any, named bool) bool {
	for _, page := range pages {
		number := toS(page)
		if number != "" && (printed == number || named && strings.HasSuffix(printed, " "+number)) {
			return true
		}
	}
	return false
}

// targetPages are the printed numbers of the pages the target's element is set on: those of the block a link leads to, and
// those of the element's other blocks when its label stands in it (at the end of a theorem that ends on a later page).
func (e *Evidence) targetPages(target *Target) []any {
	if e.printedPages == nil {
		return []any{}
	}
	block := e.blockByID(target.Block)
	if block == nil {
		return []any{}
	}
	blocks := []*Block{block}
	if label := target.record; label != nil && positive(label.Entity) && equalValues(label.Entity, label.TargetEntity) &&
		equalValues(label.Entity, block.Entity) {
		blocks = e.blocksWhere(func(other *Block) bool { return equalValues(other.Entity, label.Entity) })
	}
	printed := []any{}
	for _, block := range blocks {
		for _, page := range block.Pages {
			index, _ := page.(int64)
			number, known := e.printedPages[index]
			if known && !slices.Contains(printed, any(number)) {
				printed = append(printed, number)
			}
		}
	}
	return printed
}
