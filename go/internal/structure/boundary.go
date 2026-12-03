package structure

import (
	"fmt"

	"github.com/sarielhp/relatex/internal/areas"
	"github.com/sarielhp/relatex/internal/records"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/stream"
)

// Unavailable is the report of a stream without the structure protocol.
func Unavailable() map[string]any {
	return ResultToMap(UnavailableResult())
}

// Report is StructureEvidence.new(records, blocks).report; tree is the floats area's membership (nil: none).
func Report(all []map[string]any, tree areas.Floats, blocks []map[string]any) map[string]any {
	if fetchField(all[0], "protocol") != "0.6" {
		return Unavailable()
	}
	in := decodeStreamInput(all)
	typedBlocks := make([]BlockInput, len(blocks))
	for index, block := range blocks {
		blockType, _ := block["type"].(string)
		typedBlocks[index] = BlockInput{
			ID:     requireValue[string](fetchField(block, "id"), "a string"),
			Entity: requireValue[int64](fetchField(block, "entity"), "an integer"),
			Type:   blockType,
		}
	}
	res, err := BuildReport(in, tree, typedBlocks)
	if err != nil {
		stagefail.Fail("%s", err.Error())
	}
	return ResultToMap(res)
}

// ContextBoxes is each context record's box entity (box_entity): the records' half of a floats area's input,
// beside the pass's print-tree entities.
func ContextBoxes(all []map[string]any) map[int64]int64 {
	boxes := map[int64]int64{}
	for _, record := range all {
		if record["kind"] != "context" {
			continue
		}
		if box, ok := record["box_entity"].(int64); ok {
			boxes[requireValue[int64](record["entity"], "an integer")] = box
		}
	}
	return boxes
}

// DecodeStreamInput reads the collector's structure records.
func DecodeStreamInput(all []map[string]any) (_ StreamInput, err error) {
	defer stagefail.Recover(&err)
	if len(all) == 0 || fetchField(all[0], "protocol") != "0.6" {
		return StreamInput{}, nil
	}
	return decodeStreamInput(all), nil
}

func decodeStreamInput(all []map[string]any) StreamInput {
	in := StreamInput{
		Protocol:     "0.6",
		ListsEnabled: stream.Enabled(all[0], "lists-0.1"),
		Frames:       records.Frames(all),
		Parts:        records.BlockParts(all),
	}
	for _, record := range all {
		switch fetchField(record, "kind") {
		case "context":
			in.Contexts = append(in.Contexts, decodeContext(record))
		case "float", "caption", "equation":
			if record["type"] != "context" {
				continue
			}
			code := requireValue[string](fetchField(record, "kind"), "a string") + "_context"
			entity, hasEntity := fetchField(record, "entity").(int64)
			number, _ := record["float"].(int64)
			in.Diagnostics = append(in.Diagnostics, DiagnosticRecord{
				Code: code, Entity: entity, HasEntity: hasEntity, Float: number,
			})
		}
	}
	return in
}

func decodeContext(record map[string]any) ContextRecord {
	rawEntity, hasEntity := record["entity"]
	entity, validEntity := rawEntity.(int64)
	parent, validParent := record["parent"].(int64)
	box, hasBox := record["box_entity"].(int64)
	role, _ := fetchField(record, "role").(string)
	ctx := ContextRecord{
		Entity: entity, Parent: parent, Role: role, BoxEntity: box,
		HasBox: hasBox, ValidEntity: validEntity, ValidParent: validParent,
	}
	switch {
	case !hasEntity:
		ctx.EntityError = stagefail.Failure{Message: `key not found: "entity"`, Lookup: true}
	case !validEntity:
		ctx.EntityError = stagefail.Failure{Message: fmt.Sprintf("expected an integer, got %T", rawEntity)}
	}
	return ctx
}

// ResultToMap converts a typed structure Result into the legacy map[string]any report.
func ResultToMap(res Result) map[string]any {
	nodes := make([]any, len(res.Nodes))
	for index, node := range res.Nodes {
		content := make([]any, len(node.Content))
		for at, item := range node.Content {
			if item.IsBlock {
				content[at] = map[string]any{"block": item.Block}
			} else {
				content[at] = map[string]any{"structure": item.Structure}
			}
		}
		entry := map[string]any{"id": node.ID, "role": node.Role, "content": content}
		if node.HasContinues {
			entry["continues"] = node.Continues
		}
		nodes[index] = entry
	}
	discarded := make([]any, len(res.DiscardedEntities))
	for index, id := range res.DiscardedEntities {
		discarded[index] = id
	}
	out := map[string]any{"status": res.Status, "nodes": nodes, "discarded_entities": discarded}
	if len(res.Displaced) > 0 {
		displaced := make([]any, len(res.Displaced))
		for index, id := range res.Displaced {
			displaced[index] = id
		}
		out["displaced"] = displaced
	}
	return out
}

func fetchField(m map[string]any, key string) any {
	value, ok := m[key]
	if !ok {
		stagefail.LookupFail(key)
	}
	return value
}

func requireValue[T any](value any, kind string) T {
	typed, ok := value.(T)
	if !ok {
		stagefail.Fail("expected %s, got %T", kind, value)
	}
	return typed
}
