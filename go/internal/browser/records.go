package browser

import (
	"bytes"
	"encoding/json"
	"maps"

	"github.com/sarielhp/relatex/internal/canonjson"
)

// toCanon encodes a typed expectation struct into its canonical JSON value form
// so it can be compared directly with canonjson.Equal against browser observations.
func toCanon(value any) any {
	data, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	decoded, err := canonjson.Decode(bytes.NewReader(data))
	if err != nil {
		panic(err)
	}
	return decoded
}

// toCanonMap encodes a typed record struct into a map[string]any at the JSON boundary.
func toCanonMap(value any) map[string]any {
	return asMap(toCanon(value))
}

type expectedList struct {
	ID        any    `json:"id"`
	Type      any    `json:"type"`
	Tag       string `json:"tag"`
	ListStyle string `json:"list_style"`
}

type expectedFloat struct {
	ID          any    `json:"id"`
	Type        any    `json:"type"`
	Tag         string `json:"tag"`
	Caption     any    `json:"caption"`
	Role        any    `json:"role"`
	FloatParent any    `json:"float_parent"`
}

type expectedPageTotal struct {
	ID          any    `json:"id"`
	Count       any    `json:"count"`
	SourceLabel *any   `json:"source_label,omitempty"`
	PDFSHA256   *any   `json:"pdf_sha256,omitempty"`
	Anchor      *any   `json:"anchor,omitempty"`
	Text        string `json:"text"`
	Visible     bool   `json:"visible"`
}

func optionalField(f field) *any {
	if !f.present {
		return nil
	}
	v := f.raw
	return &v
}

type expectedCitationRow struct {
	Block      any            `json:"block"`
	Index      int64          `json:"index"`
	Identities map[string]any `json:"identities"`
	Tag        string         `json:"tag"`
	Href       any            `json:"href"`
	Keys       any            `json:"keys"`
	Targets    any            `json:"targets"`
	Continues  bool           `json:"continues"` // A later piece of a reference's one link.
}

type styleSummary struct {
	Family string `json:"family"`
	Series string `json:"series"`
	Shape  string `json:"shape"`
}

type fontFileInfo struct {
	Name string
}

type fontCatalogItem struct {
	PostScriptName any
	File           *fontFileInfo
}

type fontCatalog struct {
	Items []fontCatalogItem
}

func readFontCatalog(raw any) fontCatalog {
	catalogMap, ok := raw.(map[string]any)
	if !ok {
		return fontCatalog{}
	}
	rawItems, _ := catalogMap["items"].([]any)
	items := make([]fontCatalogItem, 0, len(rawItems))
	for _, value := range rawItems {
		itemMap := asMap(value)
		item := fontCatalogItem{PostScriptName: itemMap["postscript_name"]}
		if fileMap, hasFile := itemMap["file"].(map[string]any); hasFile {
			item.File = &fontFileInfo{Name: toS(fileMap["name"])}
		}
		items = append(items, item)
	}
	return fontCatalog{Items: items}
}

func (c fontCatalog) hasLinkedFile() bool {
	for _, item := range c.Items {
		if item.File != nil {
			return true
		}
	}
	return false
}

func (c fontCatalog) fileNames() []string {
	var names []string
	for _, item := range c.Items {
		if item.File != nil {
			names = append(names, item.File.Name)
		}
	}
	return names
}

type tableShapeEntry struct {
	Tag        string `json:"tag"`
	Attributes []any  `json:"attributes"`
}

type richRowExpect struct {
	Row        int64 `json:"row"`
	Page       any   `json:"page"`
	Occurrence int64 `json:"occurrence"`
	Role       any   `json:"role"`
}

type pictureChildNode struct {
	Tag        string            `json:"tag"`
	Attributes map[string]string `json:"attributes"`
	Children   []any             `json:"children"`
}

type anchoredLinkExpect struct {
	raw map[string]any
}

func (l anchoredLinkExpect) canon() any {
	copied := make(map[string]any, len(l.raw)+2)
	maps.Copy(copied, l.raw)
	copied["rel"] = "noopener noreferrer"
	copied["visible"] = true
	return copied
}

type verificationAssets struct {
	Count  int64 `json:"count"`
	Status *any  `json:"status,omitempty"`
}

type shrunkCellWire struct {
	Table     any `json:"table"`
	NativePX  any `json:"native_px"`
	BrowserPX any `json:"browser_px"`
}

type capturedImageWire struct {
	Path            string `json:"path"`
	SHA256          string `json:"sha256"`
	Source          string `json:"source"`
	ResolutionScale int64  `json:"resolution_scale"`
}

type sessionEvidenceWire struct {
	Browser         string `json:"browser"`
	BrowserEndpoint string `json:"browser_endpoint"`
	BrowserAttempts int64  `json:"browser_attempts"`
}
