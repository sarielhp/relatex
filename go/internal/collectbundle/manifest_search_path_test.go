package collectbundle

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestManifestRecordsTheSearchPath(t *testing.T) {
	withPath, err := json.Marshal(Manifest{TexSearchPath: "../styles//:.:"})
	if err != nil {
		t.Fatalf("json.Marshal with search path: %v", err)
	}
	if !strings.Contains(string(withPath), `"tex_search_path":"../styles//:.:"`) {
		t.Fatalf("marshal with TexSearchPath = %s, want tex_search_path key", withPath)
	}

	withoutPath, err := json.Marshal(Manifest{})
	if err != nil {
		t.Fatalf("json.Marshal without search path: %v", err)
	}
	if strings.Contains(string(withoutPath), "tex_search_path") {
		t.Fatalf("marshal without TexSearchPath = %s, want no tex_search_path key", withoutPath)
	}
}
