package reading

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/sarielhp/relatex/internal/stagefail"
)

const totPagesPackage = "7979159e363fabfc2f9e9680313683de0207157c2d5f46145f18c03eaa6c78c3"

var (
	pageTotalFields = []string{"seq", "kind", "type", "source", "package_sha256", "label", "total", "cached", "shipouts", "anchor"}
	hexDigest       = regexp.MustCompile(`\A[0-9a-f]{64}\z`)
)

// pageEvidence is DocumentPageEvidence: the document's page total (totpages), when the
// physical PDF page count proves it.
type pageEvidence struct {
	input       *StreamInput
	proof       *PageProof
	diagnostics []*Diagnostic
}

// target is the document page total target, or nil; an unprovable total is a diagnostic.
func (p *pageEvidence) target() *Target {
	rows := []*DiagnosticRecord{}
	for _, row := range p.input.Diagnostics {
		if row.Code == "document_page_total" {
			rows = append(rows, row)
		}
	}
	if len(rows) == 0 {
		return nil
	}
	target, err := p.validateTotal(rows)
	if err != nil {
		p.diagnostics = append(p.diagnostics, &Diagnostic{Code: "unsupported_document_page_total", Reason: err.Error()})
		return nil
	}
	return target
}

func (p *pageEvidence) validateTotal(rows []*DiagnosticRecord) (*Target, error) {
	if !p.input.Header.PageTotals01 {
		return nil, stagefail.Failure{Message: "Document totals require their extension"}
	}
	if len(rows) != 1 {
		return nil, stagefail.Failure{Message: "Ambiguous document page total"}
	}
	row := rows[0]
	if err := p.validateSource(row); err != nil {
		return nil, err
	}
	if err := p.validatePDF(row); err != nil {
		return nil, err
	}
	return &Target{
		Kind: "document_page_total", Label: row.Label, Number: toS(row.Total),
		Count: row.Total, Anchor: row.Anchor, PDFSHA256: p.proof.PDFSHA256,
	}, nil
}

func (p *pageEvidence) validateSource(row *DiagnosticRecord) error {
	text, isText := row.Anchor.(string)
	// totpages without hyperref writes its label with no anchor; the hyperref variant always has one.
	anchored := row.Source == "totpages-2.00-hyperref" && isText
	plain := row.Source == "totpages-2.00" && isText && text == ""
	if !row.ValidPageTotalKeys || !(anchored || plain) || row.PackageSHA256 != totPagesPackage ||
		row.Label != "TotPages" {
		return stagefail.Failure{Message: "Unknown document-total writer"}
	}
	for _, entry := range p.input.Labels {
		if equalValues(entry.Name, row.Label) {
			return stagefail.Failure{Message: "Conflicting ordinary document-total label"}
		}
	}
	count, isInt := row.Total.(int64)
	end := p.input.End
	if !isInt || count < 1 || count > 100_000 || !equalValues(row.Cached, count) || !equalValues(row.Shipouts, count) ||
		!equalValues(end.Pages, count) {
		return stagefail.Failure{Message: "Unstable source document page count"}
	}
	ordered, err := orderedNumbers(row.Seq, end.Seq)
	if err != nil {
		return err
	}
	if !ordered {
		return stagefail.Failure{Message: "Unstable source document page count"}
	}
	return nil
}

func (p *pageEvidence) validatePDF(row *DiagnosticRecord) error {
	if err := p.validateHelper(); err != nil {
		return err
	}
	proof := p.proof
	valid := proof != nil && proof.Present && proof.ValidKeys && proof.HasPDFSHA256 &&
		hexDigest.MatchString(proof.PDFSHA256) && equalValues(proof.Pages, row.Total) && proof.HasStage
	if valid {
		exit, ok := numberOf(proof.StageExit)
		if !ok {
			return fmt.Errorf("undefined method 'zero?' for %T", proof.StageExit)
		}
		valid = exit == 0 && proof.StageTimeout == false
	}
	if !valid {
		return stagefail.Failure{Message: "Independent physical PDF page count is missing or differs"}
	}
	return nil
}

func (p *pageEvidence) validateHelper() error {
	proof := p.proof
	valid := proof != nil && proof.Present && proof.HasHelper && proof.HelperValidKeys && proof.HelperAllStrings
	if !valid || !hexDigest.MatchString(proof.HelperSHA256) || !strings.HasPrefix(proof.HelperVersion, "pdfinfo version ") {
		return stagefail.Failure{Message: "Missing independent PDF helper identity"}
	}
	return nil
}
