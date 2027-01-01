package tablemodel

import (
	"bytes"
	"errors"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/schema"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// Contract is a schema of schemas/, read once per root. Each caller gets its own copy, so
// changing the returned maps and lists cannot corrupt the cached contract that later records
// are validated against.
func Contract(root, name string) map[string]any { return cloneContract(loadContract(root, name)) }

// cloneContract deep-copies a contract's JSON objects and lists.
func cloneContract(object map[string]any) map[string]any {
	if object == nil {
		return nil
	}
	out := make(map[string]any, len(object))
	for key, value := range object {
		out[key] = cloneContractValue(value)
	}
	return out
}

func cloneContractValue(value any) any {
	switch item := value.(type) {
	case map[string]any:
		return cloneContract(item)
	case []any:
		if item == nil {
			return item
		}
		out := make([]any, len(item))
		for index, entry := range item {
			out[index] = cloneContractValue(entry)
		}
		return out
	default:
		return value
	}
}

// FetchList fetches a list to iterate; an empty Lua table ({}) reads as an empty list.
func FetchList(m map[string]any, name string) []any {
	value := fetchKey(m, name)
	if object, ok := value.(map[string]any); ok && len(object) == 0 {
		return []any{}
	}
	return asList(value)
}

// Even is Integer#even? for a border width.
func Even(value any) (bool, error) {
	even, err := evenValue(value)
	return even, recordError(err)
}

// BorderX is where a cell's border starts.
func BorderX(cellWidth any, column, borderIndex int, width any, separate bool) (x any, err error) {
	defer func() {
		handleModelError(recover(), &err)
		err = recordError(err)
	}()
	return borderXValue(cellWidth, column, borderIndex, width, separate), nil
}

func checkSchema(root string, raw map[string]any, name string) (err error) {
	defer schema.Recover(&err)
	schema.Validate(raw, Contract(root, name), "$")
	return nil
}

// ValidateGridRecord checks a document grid against its schema and the table model.
func ValidateGridRecord(root string, raw, nodes map[string]any) error {
	if raw["schema_version"] == Version {
		_, _, err := ReadTable(root, raw, nodes)
		return err
	}
	_, err := ReadClassicGrid(root, raw)
	return err
}

// ReadTypedTable validates a typed grid directly against the table model without
// decoding through untyped JSON maps. Rich grids are checked with the typed
// rich-table schema validator; classic grids are normalized as in ReadTable.
func ReadTypedTable(grid *Grid, nodeTypes map[string]string) (*Table, error) {
	if grid == nil {
		return nil, recordError(modelError("expected a table grid"))
	}
	table, err := newTableChecked(grid, nodeTypes, validateTypedRichSchema)
	if err != nil {
		return nil, recordError(err)
	}
	return table, nil
}

// ReadTable validates a document grid and retains its records for serializers.
func ReadTable(root string, raw, nodes map[string]any) (*Table, *TableRecords, error) {
	if raw["schema_version"] != Version {
		normalized, err := normalizeClassicRecord(root, raw)
		if err != nil {
			return nil, nil, err
		}
		raw = normalized
	}
	dec := newGridDecoder(root)
	grid, err := dec.readGrid(raw)
	if err != nil {
		return nil, nil, recordError(err)
	}
	table, err := newTableChecked(grid, decodeNodeTypes(nodes), dec.validateSchema)
	if err != nil {
		return nil, nil, recordError(err)
	}
	return table, newTableRecords(grid, raw), nil
}

func normalizeClassicRecord(root string, raw map[string]any) (map[string]any, error) {
	if err := checkSchema(root, raw, "table-grid.schema.json"); err != nil {
		return nil, err
	}
	grid, err := DecodeGrid(raw)
	if err != nil {
		return nil, err
	}
	normalized, err := normalizeClassicGrid(grid)
	if err != nil {
		return nil, recordError(err)
	}
	return normalizedTableRecord(normalized, grid.Classic, raw), nil
}

// ReadClassicGrid reads a published classic grid or projects one from a rich record.
// Rich grids without a valid compatibility view return a nil grid.
func ReadClassicGrid(root string, raw map[string]any) (*ClassicGrid, error) {
	published := raw["schema_version"] != Version
	if published {
		if err := checkSchema(root, raw, "table-grid.schema.json"); err != nil {
			return nil, err
		}
	}
	grid, err := DecodeGrid(raw)
	if published {
		if err != nil {
			return nil, err
		}
		if err = validateClassicGrid(grid.Classic); err != nil {
			return nil, recordError(err)
		}
		return grid.Classic, nil
	}
	if err != nil {
		return nil, nil
	}
	classic, err := ClassicProjection(grid)
	if err != nil || classic == nil {
		return nil, nil
	}
	if err := checkSchema(root, classic.Record(), "table-grid.schema.json"); err != nil {
		return nil, nil
	}
	return classic, nil
}

// HeaderSourceFromRecord returns how a document grid's header cells are known.
func HeaderSourceFromRecord(root string, raw, nodes map[string]any) string {
	table := headerTableFromRecord(root, raw, nodes)
	if table == nil {
		return ""
	}
	return HeaderSourceOf(table)
}

// HeaderScopesFromRecord returns the scopes of a document grid's header cells by cell ID.
func HeaderScopesFromRecord(root string, raw, nodes map[string]any) map[string]string {
	table := headerTableFromRecord(root, raw, nodes)
	if table == nil {
		return nil
	}
	return HeaderScopes(table)
}

func headerTableFromRecord(root string, raw, nodes map[string]any) *Table {
	dec := newGridDecoder(root)
	grid, err := dec.readGrid(raw)
	if err != nil {
		panic(recordError(err))
	}
	return dec.headerTable(grid, decodeNodeTypes(nodes))
}

func (d *gridDecoder) headerTable(grid *Grid, nodeTypes map[string]string) (table *Table) {
	defer func() {
		if recover() != nil {
			table = nil
		}
	}()
	table, err := newTableChecked(grid, nodeTypes, d.validateSchema)
	if err != nil {
		return nil
	}
	return table
}

// HeaderScopesJSON returns the header scopes for a grid encoded as JSON.
func HeaderScopesJSON(root string, data []byte) map[string]string {
	grid, err := canonjson.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	mapped, _ := grid.(map[string]any)
	return HeaderScopesFromRecord(root, mapped, nil)
}

// PresentationalJSON is PresentationalRecord of a grid encoded as JSON; typeOf names the type of a node of the document.
func PresentationalJSON(root string, data []byte, typeOf func(id string) string) bool {
	grid, err := canonjson.Decode(bytes.NewReader(data))
	if err != nil {
		return false
	}
	mapped, _ := grid.(map[string]any)
	nodes := map[string]any{}
	cells, _ := mapped["cells"].([]any)
	for _, value := range cells {
		cell, _ := value.(map[string]any)
		children, _ := cell["children"].([]any)
		for _, child := range children {
			if id, ok := child.(string); ok {
				nodes[id] = map[string]any{"type": typeOf(id)}
			}
		}
	}
	return mapped != nil && PresentationalRecord(root, mapped, nodes)
}

// PresentationalRecord reports whether a document grid writes role="presentation".
func PresentationalRecord(root string, raw, nodes map[string]any) bool {
	dec := newGridDecoder(root)
	grid, err := dec.readGrid(raw)
	if err != nil {
		panic(recordError(err))
	}
	if !PresumedLayout(grid) {
		return false
	}
	table := dec.headerTable(grid, decodeNodeTypes(nodes))
	return table == nil || HeaderSourceOf(table) == ""
}

func recordError(err error) error {
	if model, ok := errors.AsType[ModelError](err); ok {
		return stagefail.Failure{Message: model.Message, Lookup: model.Lookup}
	}
	return err
}
