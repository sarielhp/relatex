package papersource

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strings"

	"github.com/sarielhp/relatex/internal/authorhints"
	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/stagefail"
)

func stripText(s string) string { return strings.Trim(s, " \t\n\v\f\r\x00") }

func degradationMessage(err error) (string, bool) {
	var failure stagefail.Failure
	ok := errors.As(err, &failure)
	return failure.Message, ok
}

type hintsContractError struct{ error }

func (e hintsContractError) Unwrap() error { return e.error }

func readAuthorHints(root, inputDir, main string, reader authorhints.Reader) (*authorhints.Hints, error) {
	bytes, err := os.ReadFile(filepath.Join(root, "schemas", "relatex-hints.schema.json"))
	if err != nil {
		return nil, err
	}
	value, err := canonjson.Decode(strings.NewReader(string(bytes)))
	if err != nil {
		return nil, err
	}
	contract, err := readObject(value)
	if err != nil {
		return nil, hintsContractError{err}
	}
	return authorhints.Read(inputDir, main, reader, contract)
}

func decodeTitleNoteMarks(records []map[string]any) []string {
	var marks []string
	for _, record := range records {
		if title, _ := record["title"].(bool); record["kind"] == "note" && record["type"] == "body" && title {
			if p, ok := record["printed"].(map[string]any); ok {
				if printed, _ := p["text"].(string); strings.TrimSpace(printed) != "" {
					marks = append(marks, strings.TrimSpace(printed))
				}
			}
		}
	}
	return marks
}

// --- PaperDoc and post-pass adapters ---

func nodeInspectionKey(node *paperdoc.Node) string {
	if node == nil {
		return ""
	}
	if node.Provenance.InspectionKey != "" {
		return node.Provenance.InspectionKey
	}
	if prov, ok := node.Extra["provenance"].(map[string]any); ok {
		key, _ := prov["inspection_key"].(string)
		return key
	}
	return ""
}

func cellSourceSerial(cell *paperdoc.Cell) int64 {
	if cell == nil || cell.Extra == nil {
		return 0
	}
	serial, _ := cell.Extra["source_cell"].(int64)
	return serial
}

func applyFlowProvenance(document *paperdoc.Document, computed map[string]NodeFlowProvenance) {
	for id, prov := range computed {
		node := document.Nodes[id]
		if node == nil {
			continue
		}
		entry := map[string]any{"inspection_key": nodeInspectionKey(node), "source_hint": node.Provenance.SourceHint}
		if existing, ok := node.Extra["provenance"].(map[string]any); ok {
			maps.Copy(entry, existing)
		}
		if prov.HasFlow {
			runs := make([]any, len(prov.Flow))
			for i, r := range prov.Flow {
				runs[i] = []any{r[0], r[1], r[2]}
			}
			entry["flow"] = runs
		}
		if prov.HasEntity {
			entry["entity"] = prov.Entity
		}
		if prov.HasFormula {
			entry["formula"] = prov.Formula
		}
		if node.Extra == nil {
			node.Extra = map[string]any{}
		}
		node.Extra["provenance"] = entry
	}
}

func externalLinkHrefs(document *paperdoc.Document) (map[string]string, error) {
	out := map[string]string{}
	if document == nil || document.ExternalLinks == nil {
		return out, nil
	}
	items, err := readObject(document.ExternalLinks["items"])
	if err != nil {
		return nil, err
	}
	for id, val := range items {
		item, err := readObject(val)
		if err != nil {
			return nil, err
		}
		if href, ok := item["href"].(string); ok {
			out[id] = href
		}
	}
	return out, nil
}

func setDocumentExtra(document *paperdoc.Document, key string, value any) {
	if document.Extra == nil {
		document.Extra = map[string]any{}
	}
	document.Extra[key] = value
}

func setDocumentStringMap(document *paperdoc.Document, key string, values map[string]string) {
	m := make(map[string]any, len(values))
	for k, v := range values {
		m[k] = v
	}
	setDocumentExtra(document, key, m)
}

func deleteDocumentExtra(document *paperdoc.Document, key string) { delete(document.Extra, key) }

// --- Encoders ---

func ptrToAny(s *string) any {
	if s == nil {
		return nil
	}
	return *s
}

func encodeProvenance(p Provenance) map[string]any {
	return map[string]any{
		"id": p.ID, "draw": p.Draw, "qualified": p.Qualified,
		"artifact_manifest_sha256": p.ArtifactManifestSHA256, "stream_sha256": p.StreamSHA256,
		"inspection_sha256": p.InspectionSHA256, "input_sha256": p.InputSHA256, "archive_sha256": p.ArchiveSHA256,
		"pdf_page_count": p.PDFPageCount, "table_paint_directory": ptrToAny(p.TablePaintDirectory),
		"source_fonts_directory": ptrToAny(p.SourceFontsDirectory), "text_paint_directory": ptrToAny(p.TextPaintDirectory),
		"producer": p.Producer, "consumer": map[string]any{"version": p.Consumer.Version, "files": p.Consumer.Files}, "scope": p.Scope,
	}
}

func encodeChapterPages(cp ChapterPages) map[string]any {
	headings := make([]any, len(cp.Headings))
	for i, h := range cp.Headings {
		headings[i] = map[string]any{"node": h.Node, "counter": h.Counter, "page": h.Page}
	}
	return map[string]any{"schema_version": cp.SchemaVersion, "headings": headings}
}

func encodePageList(pl PageList) map[string]any {
	pages := make([]any, len(pl.Pages))
	for i, p := range pl.Pages {
		entry := map[string]any{"page": p.Page, "label": p.Label, "node": p.Node}
		if p.TextOffset > 0 {
			entry["text_offset"], entry["word"] = p.TextOffset, p.Word
		}
		if p.Before != "" {
			entry["before"] = p.Before
		}
		pages[i] = entry
	}
	return map[string]any{"schema_version": pl.SchemaVersion, "labels": pl.Labels, "pages": pages}
}
