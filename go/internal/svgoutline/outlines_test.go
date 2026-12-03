package svgoutline

import "testing"

// A caller changing the returned reading must not corrupt the memoized one.
func TestForReturnsACopyOfTheCachedReading(t *testing.T) {
	svg := markerSVG("", markerUse(""))
	first := For(svg)
	if len(first.Uses) != 1 || len(first.TypedUses) != 1 || len(first.fills) != 1 || len(first.filled) != 1 {
		t.Fatalf("unexpected reading: %d uses, %d typed uses", len(first.Uses), len(first.TypedUses))
	}
	path := first.TypedUses[0].Path
	fill := first.fills[0]
	filled := first.filled[0]
	first.Uses[0]["path"] = "corrupted"
	first.Uses[0]["matrix"].([]any)[0] = -99.0
	first.TypedUses[0].Path = "corrupted"
	first.fills[0] = "corrupted"
	first.geometries[path] = "corrupted"
	first.filled[0] = -99
	if len(first.page) > 0 {
		first.page[0] = -99
	}

	second := For(svg)
	if second.Uses[0]["path"] != path {
		t.Fatalf("cached use path = %v, want %q", second.Uses[0]["path"], path)
	}
	if matrix := second.Uses[0]["matrix"].([]any); matrix[0] != 4.0 {
		t.Fatalf("cached use matrix = %v, want 4", matrix)
	}
	if second.TypedUses[0].Path != path {
		t.Fatalf("cached typed use path = %q, want %q", second.TypedUses[0].Path, path)
	}
	if second.fills[0] != fill {
		t.Fatalf("cached fill = %q, want %q", second.fills[0], fill)
	}
	if second.geometries[path] == "corrupted" {
		t.Fatal("cached geometry was corrupted")
	}
	if second.filled[0] != filled {
		t.Fatalf("cached filled use = %d, want %d", second.filled[0], filled)
	}
}
