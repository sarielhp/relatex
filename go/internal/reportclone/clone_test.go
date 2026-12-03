package reportclone

import "testing"

func TestBorrowedProjectionIsClonedWithoutReapplyingProjector(t *testing.T) {
	type marker struct{}
	// Each replacement points back to the source container currently being copied.
	// Inside the replacement the marker must keep its original value.
	values := []any{marker{}, map[string]int{"count": 1}}
	record := map[string]any{"value": marker{}, "counts": []int{1}}
	project := func(container any) func(any) (any, bool) {
		return func(v any) (any, bool) {
			_, ok := v.(marker)
			return container, ok
		}
	}
	list := Clone(values, project(values))[0].([]any)
	object := Clone(record, project(record))["value"].(map[string]any)
	if _, ok := list[0].(marker); !ok {
		t.Fatalf("projected slice element has type %T", list[0])
	}
	if _, ok := object["value"].(marker); !ok {
		t.Fatalf("projected map value has type %T", object["value"])
	}
	list[0], object["value"] = nil, nil
	list[1].(map[string]int)["count"] = 2
	object["counts"].([]int)[0] = 2
	if values[0] != (marker{}) || record["value"] != (marker{}) ||
		values[1].(map[string]int)["count"] != 1 || record["counts"].([]int)[0] != 1 {
		t.Fatal("mutating projected containers changed the source")
	}
}
