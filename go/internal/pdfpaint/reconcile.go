package pdfpaint

import (
	"fmt"
	"path/filepath"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// ReadTables decodes the reading and document fields used by table paint.
func ReadTables(root string, reading, document map[string]any) (_ []TableEntry, err error) {
	defer recoverPaintError(&err)
	return decodePaintTables(root, reading, document)
}

// TableCapture holds a table paint proof and the directory containing its evidence.
type TableCapture struct {
	Proof     *TableProof
	Directory string
}

// TableProof is a PDF paint report for classic or rich tables.
type TableProof struct {
	PDFSHA256, HelperSHA256 string
	Classic                 []ClassicTableProof
	Rich                    []RichTableProof
	FontBindings            *FontEvidence
}

// Map encodes the table paint proof for the document and the evidence file.
func (p *TableProof) Map() (map[string]any, error) {
	if p == nil {
		return nil, nil
	}
	if p.Rich != nil {
		return p.richMap()
	}
	return p.classicMap(), nil
}

func writeTableProof(directory string, proof *TableProof) error {
	record, err := proof.Map()
	if err != nil {
		return err
	}
	if err := canonjson.WriteFile(filepath.Join(directory, "paint.json"), record); err != nil {
		return stagefail.Failure{Message: err.Error()}
	}
	return nil
}

// CaptureTableEntries binds the typed table entries to the PDF paint.
func CaptureTableEntries(pdf string, tables []TableEntry) (_ TableCapture, err error) {
	defer recoverPaintError(&err)
	proof, directory, err := captureTablesTyped(pdf, tables)
	return TableCapture{Proof: proof, Directory: directory}, err
}

// ReadTextPaint captures the PDF's text paint, returning any proof refusal.
func ReadTextPaint(pdf string, mediaGroups bool, figures ...FigureBoxes) (_ TextPaintProof, _ string, err error) {
	defer recoverPaintError(&err)
	proof, directory := captureText(pdf, mediaGroups, figures...)
	return proof, directory, nil
}

// Map encodes the text paint proof as a document field.
func (p TextPaintProof) Map() map[string]any { return textProofToMap(p) }

// The trace, command and table libraries still raise their refusals. Keep their
// concrete types so the document assembler degrades only a stage failure.
func recoverPaintError(err *error) {
	switch failure := recover().(type) {
	case nil:
	case stagefail.ArgumentError:
		*err = stagefail.ReturnedArgumentError{ArgumentError: failure}
	case error:
		*err = failure
	default:
		*err = fmt.Errorf("%v", failure)
	}
}
