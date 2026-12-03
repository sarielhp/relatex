package tablemodel

import "github.com/sarielhp/relatex/internal/authorhints"

// applyHintFixture applies hints through ApplyHints (nil and empty hints included, so a test of no hints still
// exercises the production path) and copies the typed result back into the fixture records.
func applyHintFixture(document map[string]any, hints *authorhints.Hints) []string {
	dec := newGridDecoder("")
	doc := decodeHintDocument(document, dec)
	unmatched, mutated := ApplyHints(doc, hints)
	for _, grid := range mutated {
		raw := dec.rawGrids[grid]
		if raw == nil {
			continue
		}
		if grid.HasAuthorHeaderRows {
			raw[AuthorHeaderRows] = grid.RawAuthorHeaderRows
		}
		if grid.HasAuthorHeaderColumns {
			raw[AuthorHeaderColumns] = grid.RawAuthorHeaderColumns
		}
	}
	return unmatched
}

// captionNumberFixture reads the caption number using the hint fixture nodes.
func captionNumberFixture(nodes map[string]any, floatID string) string {
	return captionNumber(decodeHintNodes(nodes, newGridDecoder("")), floatID)
}

func decodeHintDocument(document map[string]any, dec *gridDecoder) *HintDocument {
	nodes, _ := document["nodes"].(map[string]any)
	labelsRaw, _ := document["labels"].(map[string]any)
	labels := make(map[string]HintLabel, len(labelsRaw))
	for name, value := range labelsRaw {
		entry := asMap(value)
		target, _ := entry["target"].(string)
		num, _ := entry["number"].(string)
		labels[name] = HintLabel{Target: target, Number: num}
	}
	return &HintDocument{
		Nodes:  decodeHintNodes(nodes, dec),
		Labels: labels,
	}
}

func decodeHintNodes(nodes map[string]any, dec *gridDecoder) map[string]*HintNode {
	result := make(map[string]*HintNode, len(nodes))
	for id, value := range nodes {
		nm, ok := value.(map[string]any)
		if !ok {
			continue
		}
		hn := &HintNode{ID: id}
		hn.Type, _ = nm["type"].(string)
		for _, child := range listOf(nm["children"]) {
			if name, isStr := child.(string); isStr {
				hn.Children = append(hn.Children, name)
			}
		}
		for _, spanVal := range listOf(nm["content"]) {
			sm := asMap(spanVal)
			hs := HintSpan{}
			hs.Type, _ = sm["type"].(string)
			hs.ID, _ = sm["id"].(string)
			hs.Text, _ = sm["text"].(string)
			if hs.Type == "table_grid" {
				if gm, isMap := sm["grid"].(map[string]any); isMap {
					grid, err := dec.readGrid(gm)
					if err != nil {
						panic(err)
					}
					hs.Grid = grid
				}
			}
			hn.Content = append(hn.Content, hs)
		}
		result[id] = hn
	}
	return result
}
