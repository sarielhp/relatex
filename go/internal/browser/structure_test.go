package browser

import (
	"reflect"
	"testing"
)

// The page mark of a reference shows nowhere on the page; a graphic's page stays compared.
func TestWithoutSourcesDropsThePageMarkOfAReference(t *testing.T) {
	reference := map[string]any{"type": "reference", "text": "5", "page": "true", "use": int64(1)}
	graphic := map[string]any{"type": "rendered_graphic", "page": int64(5)}
	want := []any{map[string]any{"type": "reference", "text": "5"}, graphic}
	if got := withoutSources([]any{reference, graphic}); !reflect.DeepEqual(got, want) {
		t.Errorf("projected %v, want %v", got, want)
	}
}
