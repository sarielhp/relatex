package paperdoc

import (
	"maps"
)

// typedPass runs a pass over typed nodes on node objects written as maps, and writes what it changed in each
// node's content spans back into those maps (the tests keep their literal objects).
func typedPass(nodes map[string]any, pass func(map[string]*Node) int) int {
	typed := nodesFromMap(nodes)
	count := pass(typed)
	for id, value := range nodes {
		original, _ := value.(map[string]any)["content"].([]any)
		for index, span := range typed[id].Content {
			target := original[index].(map[string]any)
			clear(target)
			maps.Copy(target, span.Map())
		}
	}
	return count
}

// readingOf is a reading decoded from the parts a test gives, with the required fields it leaves out defaulted
// (each block's too: blockDefaults).
func readingOf(parts map[string]any) *readingIn {
	reading := mergeMap(map[string]any{"status": "verified", "blocks": []any{}, "structure": map[string]any{"status": "verified", "nodes": []any{}},
		"notes": map[string]any{"status": "verified", "notes": []any{}, "diagnostics": []any{}}, "targets": []any{}, "diagnostics": []any{},
		"math_rows": []any{}}, parts)
	blocks := []any{}
	for _, block := range reading["blocks"].([]any) {
		blocks = append(blocks, blockDefaults(block.(map[string]any)))
	}
	reading["blocks"] = blocks
	return decodeReading(reading)
}

func blockDefaults(block map[string]any) map[string]any {
	return mergeMap(map[string]any{"id": "", "type": "paragraph", "entity": int64(0), "content": []any{}}, block)
}

// blockOf is one reading block decoded, its required fields defaulted.
func blockOf(block map[string]any) *blockIn { return decodeBlocks([]any{blockDefaults(block)})[0] }

// typedNodes are node objects as typed nodes.
func typedNodes(nodes map[string]any) map[string]*Node { return nodesFromMap(nodes) }
func mergeMap(base, extra map[string]any) map[string]any {
	out := make(map[string]any, len(base)+len(extra))
	maps.Copy(out, base)
	maps.Copy(out, extra)
	return out
}
