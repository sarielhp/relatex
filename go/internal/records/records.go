// Package records is the typed protocol of the collector's structural facts (plans/architecture-plan-merged-2026-11-24.md,
// step F1): record kinds of their own that replaced the structural codes once sent as diagnostics from tex/*.lua,
// decoded into typed structs. Each kind carries a type naming what the former code said (schemas/event.schema.json).
//
// The decoders take the stream's records as decoded JSON objects (map[string]any, what stream.Load holds) and return
// typed values, so no reader looks a field up by name.
package records

import (
	"encoding/json"
	"fmt"
)

// BlockPart is a proof or theorem a heading interrupted (type interrupted: Entity is the part that ends) or its later
// part (type continued: Entity is the new part, Of the block's first part). Kind block_part.
type BlockPart struct {
	Type   string `json:"type"`
	Entity int64  `json:"entity"`
	Of     int64  `json:"of"`
	Role   string `json:"role"`
}

// Frame is a beamer frame title's frame and page (type page: Page is the continuation count, 0 for a frame that does
// not break). Kind frame.
type Frame struct {
	Type   string `json:"type"`
	Entity int64  `json:"entity"`
	Frame  int64  `json:"frame"`
	Page   int64  `json:"page"`
}

// BlockParts decodes the block_part records.
func BlockParts(records []map[string]any) []BlockPart {
	return decode[BlockPart](records, "block_part")
}

// Frames decodes the frame records.
func Frames(records []map[string]any) []Frame { return decode[Frame](records, "frame") }

// decode is the one place a record of a typed kind turns into its struct: the record was checked against the stream
// schema, so a field of the wrong JSON type is a broken contract.
func decode[T any](records []map[string]any, kind string) []T {
	result := []T{}
	for _, record := range records {
		if record["kind"] != kind {
			continue
		}
		data, err := json.Marshal(record)
		if err != nil {
			panic(fmt.Sprintf("records: %s record: %v", kind, err))
		}
		var value T
		if err := json.Unmarshal(data, &value); err != nil {
			panic(fmt.Sprintf("records: %s record: %v", kind, err))
		}
		result = append(result, value)
	}
	return result
}
