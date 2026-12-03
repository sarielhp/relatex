package paintmodel

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/schema"
)

type tableProof struct {
	pdfSHA256 string
	tables    []tableEntry
}

type tableEntry struct {
	id         string
	gridSHA256 string
	color      string
	page       int64
	fragments  []paintFragment
}

type gridSpan struct {
	id      string
	idErr   error
	grid    any // The original grid is hashed without changing its JSON representation.
	hasGrid bool
}

func contract(root, name string) (map[string]any, error) {
	file, err := os.Open(filepath.Join(root, "schemas", name))
	if err != nil {
		return nil, schema.ContractError{Err: fmt.Errorf("pdfpaint: read contract: %w", err)}
	}
	defer func() { _ = file.Close() }()
	value, err := canonjson.Decode(file)
	if err != nil {
		return nil, schema.ContractError{Err: fmt.Errorf("pdfpaint: parse contract: %w", err)}
	}
	var read recordReader
	record := recordValue(&read, value)
	return record, read.err
}

// ValidateTables checks a document's table paint proof against its grids.
func ValidateTables(root string, document map[string]any) error {
	value := document["table_paint"]
	if !truthy(value) {
		return nil
	}
	var read recordReader
	record := recordValue(&read, value)
	if read.err != nil {
		return read.err
	}
	version, _ := record["schema_version"].(string)
	name, rich := richContracts[version]
	if !rich {
		name = "table-paint.schema.json"
	}
	shape, err := contract(root, name)
	if err != nil {
		return err
	}
	if err := schema.Check(value, shape, "$"); err != nil {
		return err
	}
	return validateTableRecord(document, record, version, rich)
}

func validateTableRecord(document, record map[string]any, version string, rich bool) error {
	bindings := FontProof{}
	var err error
	if rich && version != geometryProof {
		bindings.Encodings, err = readPaintEncodings(record["font_encodings"])
		if err != nil {
			return err
		}
	}
	grids, err := readGridSpans(document, !rich)
	if err != nil {
		return err
	}
	if version == RichVersion {
		bindings.Names, err = readRichFontNames(record, grids, bindings.Encodings)
		if err != nil {
			return err
		}
	}
	proof, err := readTableProof(record, rich)
	if err != nil {
		return err
	}
	byID, err := checkTableCoverage(proof, grids, rich)
	if err != nil {
		return err
	}
	for _, table := range proof.tables {
		grid := byID[table.id]
		if err := table.checkGridDigest(grid, rich); err != nil {
			return err
		}
		if rich {
			if err := table.checkFragments(grid.grid, version, bindings); err != nil {
				return err
			}
		}
	}
	if rich && version != geometryProof {
		if err := proof.checkPageBindings(); err != nil {
			return err
		}
	}
	return proof.checkPageTotals(document, rich)
}

// readTableProof decodes the fields guaranteed by the selected table paint schema.
// Fragment details are read when binding against the native grid.
func readTableProof(record map[string]any, rich bool) (tableProof, error) {
	var read recordReader
	proof := tableProof{pdfSHA256: readText(&read, record, "pdf_sha256")}
	for _, value := range readList(&read, record, "tables") {
		entry := recordValue(&read, value)
		table := tableEntry{id: readText(&read, entry, "id"), gridSHA256: readText(&read, entry, "grid_sha256")}
		if rich {
			table.color, _ = entry["color"].(string)
			for _, value := range readList(&read, entry, "fragments") {
				table.fragments = append(table.fragments, readPaintFragment(&read, recordValue(&read, value)))
			}
		} else {
			table.page = readInt(&read, entry, "page")
		}
		proof.tables = append(proof.tables, table)
	}
	return proof, read.err
}

func readGridSpans(document map[string]any, ordered bool) ([]gridSpan, error) {
	var read recordReader
	nodes := readRecord(&read, document, "nodes")
	ids := make([]string, 0, len(nodes))
	if ordered {
		for _, id := range readList(&read, document, "block_order") {
			ids = append(ids, readValue[string](&read, id, "a string"))
		}
	} else {
		for id := range nodes {
			ids = append(ids, id)
		}
	}
	var result []gridSpan
	for _, id := range ids {
		node := readRecord(&read, nodes, id)
		if _, present := node["content"]; !present && !ordered {
			continue
		}
		content := readList(&read, node, "content")
		result = appendGridSpans(&read, result, content)
	}
	return result, read.err
}

func appendGridSpans(read *recordReader, grids []gridSpan, content []any) []gridSpan {
	for _, value := range content {
		span := recordValue(read, value)
		if span["type"] != "table_grid" {
			continue
		}
		var identity recordReader
		id := readText(&identity, span, "id")
		grid, hasGrid := span["grid"]
		grids = append(grids, gridSpan{id: id, idErr: identity.err, grid: grid, hasGrid: hasGrid})
	}
	return grids
}

func checkTableCoverage(proof tableProof, grids []gridSpan, rich bool) (map[string]gridSpan, error) {
	found := make([]string, 0, len(proof.tables))
	for _, table := range proof.tables {
		found = append(found, table.id)
	}
	expected := make([]string, 0, len(grids))
	byID := make(map[string]gridSpan, len(grids))
	for _, grid := range grids {
		if grid.idErr != nil {
			return nil, grid.idErr
		}
		expected = append(expected, grid.id)
		byID[grid.id] = grid
	}
	if rich {
		return byID, validateRichInventory(found, expected)
	}
	return byID, validateClassicCoverage(found, expected)
}

func (g gridSpan) record(read *recordReader) any {
	if !g.hasGrid && read.err == nil {
		read.err = missingKey("grid")
	}
	return g.grid
}

func (t tableEntry) checkGridDigest(grid gridSpan, rich bool) error {
	if !grid.hasGrid {
		return missingKey("grid")
	}
	digest, err := DigestOf(grid.grid)
	if err != nil {
		return err
	}
	if t.gridSHA256 == digest {
		return nil
	}
	if rich {
		return refusal("Rich paint belongs to another grid")
	}
	return refusal("Table paint belongs to another grid")
}

func (p tableProof) checkPageTotals(document map[string]any, rich bool) error {
	totals, err := readPageTotals(document)
	if err != nil {
		return err
	}
	for _, total := range totals {
		within, err := p.pagesWithin(total, rich)
		if err != nil {
			return err
		}
		if total.digestErr != nil {
			return total.digestErr
		}
		if total.pdfSHA256 == p.pdfSHA256 && within {
			continue
		}
		if rich {
			return refusal("Rich paint PDF binding differs")
		}
		return refusal("Table paint PDF identity differs from page totals")
	}
	return nil
}

func (p tableProof) pagesWithin(total pageTotal, rich bool) (bool, error) {
	for _, table := range p.tables {
		if !rich {
			within, err := total.includes(table.page)
			if err != nil || !within {
				return within, err
			}
		}
		for _, fragment := range table.fragments {
			within, err := total.includes(fragment.page)
			if err != nil || !within {
				return within, err
			}
		}
	}
	return true, nil
}

func (p tableProof) checkPageBindings() error {
	groups := map[int64][]PageFragmentSummary{}
	order := []int64{}
	for _, table := range p.tables {
		for _, fragment := range table.fragments {
			if _, seen := groups[fragment.page]; !seen {
				order = append(order, fragment.page)
			}
			summary, err := fragment.summary()
			if err != nil {
				return err
			}
			groups[fragment.page] = append(groups[fragment.page], summary)
		}
	}
	for _, page := range order {
		if err := validatePageFragmentSummaries(groups[page]); err != nil {
			return err
		}
	}
	return nil
}
