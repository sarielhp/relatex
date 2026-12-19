package paperdoc

import (
	"reflect"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/extlinks"
	"github.com/sarielhp/relatex/internal/figures"
	"github.com/sarielhp/relatex/internal/mediamodel"
)

func TestTypedAssetsRoundTripAndOwnership(t *testing.T) {
	digest := strings.Repeat("a", 64)
	cases := []struct {
		name      string
		json      string
		wantTyped bool
		wantExtra bool
		wantIDs   []string
	}{
		{
			name:      "unverified canonical",
			json:      `{"status":"unverified"}`,
			wantTyped: true,
			wantIDs:   []string{},
		},
		{
			name:      "source_verified canonical",
			json:      `{"items":{"` + digest + `":{"metadata":{},"schema_version":"media-1","sha256":"` + digest + `"}},"status":"source_verified"}`,
			wantTyped: true,
			wantIDs:   []string{digest},
		},
		{
			name:      "unknown key stays in Extra",
			json:      `{"extra":true,"status":"unverified"}`,
			wantExtra: true,
			wantIDs:   []string{},
		},
		{
			name:      "non-map item stays in Extra",
			json:      `{"items":{"bad":"text"},"status":"source_verified"}`,
			wantExtra: true,
			wantIDs:   []string{"bad"},
		},
		{
			name:      "missing status stays in Extra",
			json:      `{"items":{"` + digest + `":{"sha256":"` + digest + `"}}}`,
			wantExtra: true,
			wantIDs:   []string{digest},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := canonjson.Decode(strings.NewReader(tc.json))
			if err != nil {
				t.Fatal(err)
			}
			doc := FromMap(map[string]any{"assets": raw})
			if (doc.Assets != nil) != tc.wantTyped {
				t.Fatalf("typed = %v, want %v (assets=%#v extra=%#v)", doc.Assets != nil, tc.wantTyped, doc.Assets, doc.Extra)
			}
			_, inExtra := doc.Extra["assets"]
			if inExtra != tc.wantExtra {
				t.Fatalf("inExtra = %v, want %v", inExtra, tc.wantExtra)
			}
			if !doc.HasAssets() {
				t.Fatal("HasAssets = false")
			}
			if got := doc.AssetIDs(); !reflect.DeepEqual(got, tc.wantIDs) {
				t.Fatalf("AssetIDs = %v, want %v", got, tc.wantIDs)
			}
			out, err := canonjson.Marshal(doc.Map()["assets"])
			if err != nil || string(out) != tc.json {
				t.Fatalf("round trip = %s, want %s (%v)", out, tc.json, err)
			}
		})
	}
	// Ownership: mutating source map after FromMap does not change doc.Assets.
	src := map[string]any{"status": "source_verified", "items": map[string]any{digest: map[string]any{"sha256": digest}}}
	doc := FromMap(map[string]any{"assets": src})
	src["items"].(map[string]any)[digest].(map[string]any)["sha256"] = "mutated"
	item, ok := doc.AssetItem(digest)
	if !ok || item["sha256"] != digest {
		t.Fatalf("doc.Assets aliased input map: %#v", item)
	}
}

func TestTypedExternalLinksRoundTripAndHelpers(t *testing.T) {
	id := "n-" + strings.Repeat("b", 64)
	cases := []struct {
		name      string
		json      string
		wantTyped bool
		wantExtra bool
		wantHref  string
	}{
		{
			name:      "canonical graph",
			json:      `{"items":{"` + id + `":{"href":"https://example.org","native":1}},"schema_version":"external-links-1"}`,
			wantTyped: true,
			wantHref:  "https://example.org",
		},
		{
			name:      "canonical empty items",
			json:      `{"items":{},"schema_version":"external-links-1"}`,
			wantTyped: true,
		},
		{
			name:      "missing schema_version stays in Extra",
			json:      `{"items":{"` + id + `":{"href":"https://example.org","native":1}}}`,
			wantExtra: true,
			wantHref:  "https://example.org",
		},
		{
			name:      "legacy links array stays in Extra",
			json:      `{"links":[{"href":"https://legacy.example","id":"` + id + `"}]}`,
			wantExtra: true,
			wantHref:  "https://legacy.example",
		},
		{
			name:      "extra field on item stays in Extra",
			json:      `{"items":{"` + id + `":{"extra":1,"href":"https://example.org","native":1}},"schema_version":"external-links-1"}`,
			wantExtra: true,
			wantHref:  "https://example.org",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := canonjson.Decode(strings.NewReader(tc.json))
			if err != nil {
				t.Fatal(err)
			}
			doc := FromMap(map[string]any{"external_links": raw})
			if (doc.ExternalLinks != nil) != tc.wantTyped {
				t.Fatalf("typed = %v, want %v", doc.ExternalLinks != nil, tc.wantTyped)
			}
			_, inExtra := doc.Extra["external_links"]
			if inExtra != tc.wantExtra {
				t.Fatalf("inExtra = %v, want %v", inExtra, tc.wantExtra)
			}
			if !doc.HasExternalLinks() {
				t.Fatal("HasExternalLinks = false")
			}
			if got := doc.ExternalLinkHrefs()[id]; got != tc.wantHref {
				t.Fatalf("ExternalLinkHrefs[%s] = %q, want %q", id, got, tc.wantHref)
			}
			out, err := canonjson.Marshal(doc.Map()["external_links"])
			if err != nil || string(out) != tc.json {
				t.Fatalf("round trip = %s, want %s (%v)", out, tc.json, err)
			}
		})
	}
	// Clone ownership check.
	g := &extlinks.Graph{SchemaVersion: extlinks.Version, Items: map[string]extlinks.LinkItem{id: {Href: "https://a", Native: 1}}}
	copied := g.Clone()
	g.Items[id] = extlinks.LinkItem{Href: "https://b", Native: 2}
	if got, ok := copied.Href(id); !ok || got != "https://a" {
		t.Fatalf("Clone aliased original: %q, %v", got, ok)
	}
}

func TestFigureStemsMatchesMapStems(t *testing.T) {
	a1, a2 := "asset1", "asset2"
	s1, s2 := "figs/alpha.pdf", "figs/beta.png"
	doc := &Document{
		BlockOrder: []string{"b1", "b2"},
		Nodes: map[string]*Node{
			"b1": {ID: "b1", Type: "paragraph", Content: []*Span{
				{Type: "image", Asset: &a1, Source: &s1},
				{Type: "symbol", Image: &Span{Type: "image", Asset: &a2, Source: &s2}},
			}},
			"b2": {ID: "b2", Type: "paragraph", Content: []*Span{
				{Type: "image", Asset: &a1, Source: &s1},
			}},
		},
	}
	got := doc.FigureStems("")
	want := figures.Stems("", doc.Map())
	if got.StemOf(a1, s1) != want.StemOf(a1, s1) || got.StemOf(a2, s2) != want.StemOf(a2, s2) {
		t.Fatalf("FigureStems = (%q, %q), want (%q, %q)", got.StemOf(a1, s1), got.StemOf(a2, s2), want.StemOf(a1, s1), want.StemOf(a2, s2))
	}
	// Nil document returns empty Names without panicking.
	if (*Document)(nil).FigureStems("").StemOf(a1, s1) == "" {
		t.Fatal("nil doc FigureStems returned empty stem")
	}
}

func TestAssetsInventoryNullAndClone(t *testing.T) {
	raw, err := canonjson.Decode(strings.NewReader(`{"assets":null}`))
	if err != nil {
		t.Fatal(err)
	}
	doc := FromMap(raw.(map[string]any))
	if doc.HasAssets() {
		t.Fatal("null assets reported HasAssets=true")
	}
	got, present := doc.Map()["assets"]
	if !present || got != nil {
		t.Fatalf("null assets round trip = (%#v, %v), want (nil, true)", got, present)
	}
	inv := &mediamodel.Inventory{Status: "source_verified", Items: map[string]map[string]any{"k": {"sha256": "v"}}}
	cloned := inv.Clone()
	inv.Items["k"]["sha256"] = "changed"
	if item, ok := cloned.Item("k"); !ok || item["sha256"] != "v" {
		t.Fatalf("Inventory.Clone aliased original: %#v", item)
	}
}
