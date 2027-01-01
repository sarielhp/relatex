package engine

import (
	"reflect"
	"testing"
)

// The engine stage is keyed by this identity: one folder built with another main file is another
// paper, though its archive's bytes are the same.
func TestSourceIdentityTellsMainFilesApart(t *testing.T) {
	record := func(main string) map[string]any {
		identity, err := SourceIdentity(map[string]any{"zip_sha256": "abc", "main": main})
		if err != nil {
			t.Fatal(err)
		}
		return identity.Record()
	}
	if reflect.DeepEqual(record("min.tex"), record("t.tex")) {
		t.Errorf("two main files of one archive share the identity %v", record("t.tex"))
	}
}
