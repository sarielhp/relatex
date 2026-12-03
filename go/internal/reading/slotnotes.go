package reading

import (
	"github.com/sarielhp/relatex/internal/inline"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// AdoptNoteCalls gives a flow item whose block the table projection folded into a table cell the block that holds its
// note call now. A note mark set in a tabular cell (a title's \thanks in the author tabular) is read as a block of
// its own; the projection moves its note_reference into the cell's content, so the item's block is no block of the
// report and its glyph has no node (papers3/0565, papers6/0316). The call keeps its id, which names the new holder.
func (e *Evidence) AdoptNoteCalls(result map[SlotKey]string, report ReportRecord) (err error) {
	defer stagefail.Recover(&err)
	blocks, err := report.blockRecords()
	if err != nil {
		return err
	}
	known, holders := map[string]bool{}, map[string]string{}
	for _, value := range blocks {
		block := expectMap(value)
		id, _ := block["id"].(string)
		known[id] = true
		content, _ := block["content"].([]any)
		for _, span := range inline.Deep(content) {
			if call, _ := span["id"].(string); call != "" && span["type"] == "note_reference" {
				holders[call] = id
			}
		}
	}
	for key, block := range e.slotBlocks {
		if known[block.ID] {
			continue
		}
		for _, span := range block.Content {
			if holder := holders[span.ID]; span.ID != "" && span.Type == "note_reference" && holder != "" {
				result[key] = holder
				break
			}
		}
	}
	return nil
}
