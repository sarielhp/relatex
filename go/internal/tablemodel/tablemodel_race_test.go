package tablemodel

import (
	"path/filepath"
	"sync"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
)

// mutateContract writes through every object and list of a caller's copy.
func mutateContract(value any) {
	switch item := value.(type) {
	case map[string]any:
		item["mutated"] = true
		for _, child := range item {
			mutateContract(child)
		}
	case []any:
		if len(item) > 0 {
			item[0] = "mutated"
		}
		for _, child := range item {
			mutateContract(child)
		}
	}
}

// TestConcurrentContractCopies: concurrent callers fetch, mutate and refetch table contracts;
// the shared cache stays untouched, so every refetch equals the contract before the mutation.
func TestConcurrentContractCopies(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	names := []string{"table-grid.schema.json", "table-paint.schema.json", "rich-table.schema.json"}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 25 {
				for _, name := range names {
					first := Contract(root, name)
					data, err := canonjson.Marshal(first)
					if err != nil {
						t.Errorf("marshal contract: %v", err)
						return
					}
					mutateContract(first)
					again, err := canonjson.Marshal(Contract(root, name))
					if err != nil || string(again) != string(data) {
						t.Errorf("%s: contract changed after a caller mutation (%v)", name, err)
						return
					}
				}
			}
		})
	}
	wg.Wait()
}
