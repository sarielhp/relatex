package pdffonts

import (
	"embed"
	"strings"
	"sync"
)

// The public Adobe character collections (Adobe-GB1, -CNS1, -Japan1, -Korea1) number their CIDs
// the same in every font that claims the collection, and Adobe publishes the CID -> Unicode map of
// each (Adobe-<ordering>-UCS2, BSD license, kept whole beside the data). A CID-keyed figure font
// of such a collection read through Identity-H names its characters by that map alone, exact by
// construction: no installed font is needed and none is consulted for those CIDs.

//go:embed cidmaps/*
var collectionMaps embed.FS

var (
	collectionLock  sync.Mutex
	collectionCache = map[string]map[int]string{}
)

// collectionUnicode is the CID -> UTF-16 hex map of Adobe's collection with that ordering ("GB1");
// nil for any other registry or ordering.
func collectionUnicode(registry, ordering string) map[int]string {
	registry, ordering = pdfText(registry), pdfText(ordering)
	if registry != "Adobe" {
		return nil
	}
	switch ordering {
	case "GB1", "CNS1", "Japan1", "Korea1":
	default:
		return nil
	}
	collectionLock.Lock()
	defer collectionLock.Unlock()
	if mapped, ok := collectionCache[ordering]; ok {
		return mapped
	}
	data, err := collectionMaps.ReadFile("cidmaps/Adobe-" + ordering + "-UCS2")
	if err != nil {
		return nil
	}
	mapped, width := ReadCMap(string(data))
	if width != 2 {
		mapped = nil
	}
	collectionCache[ordering] = mapped
	return mapped
}

// pdfText is a PDF string object's text: no literal parentheses.
func pdfText(value string) string {
	return strings.TrimSuffix(strings.TrimPrefix(value, "("), ")")
}

// collectionOf is the CID -> text map of the collection a CIDFont belongs to when its codes are its
// CIDs (Encoding Identity-H or -V); nil otherwise.
func (x *Fixer) collectionOf(parent, cid map[string]any) map[int]string {
	if parent["/Encoding"] != "/Identity-H" && parent["/Encoding"] != "/Identity-V" {
		return nil
	}
	info, _ := x.store.Resolve(cid["/CIDSystemInfo"]).(map[string]any)
	registry, _ := info["/Registry"].(string)
	ordering, _ := info["/Ordering"].(string)
	return collectionUnicode(registry, ordering)
}
