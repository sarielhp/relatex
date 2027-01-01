package core

// CitationCall is one citation command the document records: its id and the keys it cites.
type CitationCall struct {
	ID   string
	Keys []string
}

// CitationEntry is one bibliography item the document records: its id and key, the number LaTeX printed ("" for an
// author-year item) and the blocks that print it (FirstBlock the first, "" for none).
type CitationEntry struct {
	ID         string
	Key        string
	Number     string
	FirstBlock string
	Blocks     []string
}

// Citations is the citation index (decision 204), built once from the document's records: the calls by id, the
// entries in order, the item each key names with the number it printed and the entries each block prints.
type Citations struct {
	calls   map[string]CitationCall
	entries []CitationEntry
	items   map[string]citedItem
	byBlock map[string][]CitationEntry
	links   map[int64]string
}

// citedItem is the item a key names, by its id, and the number printed for the key, "" for none.
type citedItem struct{ id, label string }

// Linked records the key each citation link of the document leads to, by the link's id.
func (c *Citations) Linked(links map[int64]string) *Citations {
	c.links = links
	return c
}

// LinkedKey is the key a printed citation link leads to, "" for words outside of one.
func (c *Citations) LinkedKey(link *int64) string {
	if link == nil {
		return ""
	}
	return c.links[*link]
}

// NewCitations indexes the document's citation calls and entries. A key naming several items (a repeated or empty
// \bibitem key) names only the last, the item LaTeX numbers its citations with.
func NewCitations(calls map[string]CitationCall, entries []CitationEntry) *Citations {
	index := &Citations{calls: calls, entries: entries, items: map[string]citedItem{},
		byBlock: map[string][]CitationEntry{}}
	for _, entry := range entries {
		// An author-year item prints no label (its number is ""): no citation text shows one.
		item := citedItem{entry.ID, entry.Number}
		if item.label == "" {
			item.label = index.items[entry.Key].label
		}
		index.items[entry.Key] = item
	}
	for _, entry := range entries {
		if entry.FirstBlock != "" {
			index.byBlock[entry.FirstBlock] = append(index.byBlock[entry.FirstBlock], entry)
		}
	}
	return index
}

// Entries is every bibliography item in document order.
func (c *Citations) Entries() []CitationEntry { return c.entries }

// Call is the citation command with the id.
func (c *Citations) Call(id string) (CitationCall, bool) {
	call, ok := c.calls[id]
	return call, ok
}

// Label is the number the key's item printed; false for an author-year item or an unknown key.
func (c *Citations) Label(key string) (string, bool) {
	label := c.items[key].label
	return label, label != ""
}

// Cited reports whether the entry is the item its key names (the last item of a repeated key).
func (c *Citations) Cited(entry CitationEntry) bool { return c.items[entry.Key].id == entry.ID }

// InBlock is the entries the block prints first (several for a merged REVTeX item), nil for none.
func (c *Citations) InBlock(id string) []CitationEntry { return c.byBlock[id] }
