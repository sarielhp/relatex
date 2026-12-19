package core

import "testing"

// Assets remembers each written image until a render resets it; the figure names and the prefix are kept as set.
func TestAssetsRecordResetAndPrefix(t *testing.T) {
	assets := New(DocFacts{}, nil).Assets
	assets.Record("k", "figs/a.png")
	if name, ok := assets.Written("k"); !ok || name != "figs/a.png" {
		t.Fatalf("Written = %q, %v", name, ok)
	}
	assets.Reset()
	if _, ok := assets.Written("k"); ok {
		t.Fatal("Reset kept a written image")
	}
	if assets.Names() != nil {
		t.Fatal("names before the first image")
	}
	assets.SetPrefix("../")
	if assets.Prefix() != "../" {
		t.Fatalf("Prefix = %q", assets.Prefix())
	}
}
