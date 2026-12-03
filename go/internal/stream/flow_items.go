package stream

import "github.com/sarielhp/relatex/internal/stagefail"

// flowHasItem checks the items of a flow_candidate in stream order.
func flowHasItem(record map[string]any, test func(map[string]any) bool) bool {
	if record["kind"] != "flow_candidate" {
		return false
	}
	value := fetchField(record, "items")
	list, ok := value.([]any)
	if !ok {
		stagefail.Fail("expected an array, got %T", value)
	}
	for _, item := range list {
		if test(asRecordMap(item)) {
			return true
		}
	}
	return false
}

func flowHasField(record map[string]any, keys ...string) bool {
	return flowHasItem(record, func(item map[string]any) bool {
		for _, key := range keys {
			if _, ok := item[key]; ok {
				return true
			}
		}
		return false
	})
}
