package papersource

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/assets"
	"github.com/sarielhp/relatex/internal/frontpage"
	"github.com/sarielhp/relatex/internal/media"
	"github.com/sarielhp/relatex/internal/mediamodel"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/sourcealt"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// The pictures a page decoration prints (decision 016, amendment 3): a flow item of the box whose text the collector
// excluded as decoration, such as the Creative Commons badge before the license notice of an ACM paper. The reading
// keeps none of that box, so its picture is bound here and its file added to the document's assets.

// decorationPlace names one decoration of the document.
type decorationPlace struct {
	page, candidate int64
	source          string
}

// noticePicture is one image item of a decoration's box, and the decoration it stands in.
type noticePicture struct {
	at    decorationPlace
	owner int64
	slot  int64
	seq   any
	item  map[string]any
}

// attachNoticeMedia gives the document's page decorations the pictures their boxes print.
func (s *Source) attachNoticeMedia(records []map[string]any, document *paperdoc.Document) error {
	s.declareDescriptionMacros(records)
	rows := document.PageDecorations
	if document.Frontmatter != nil {
		rows = document.Frontmatter.Decorations
	}
	if len(rows) == 0 {
		return nil
	}
	evidence, err := frontpage.DecodeDecorationEvidence(records)
	if err != nil {
		return err
	}
	pictures := noticePictures(records, evidence.Glyphs)
	if len(pictures) == 0 {
		return nil
	}
	for _, picture := range pictures {
		at := slices.IndexFunc(rows, func(row frontpage.Decoration) bool {
			return row.Page == picture.at.page && row.Candidate == picture.at.candidate && row.Source == picture.at.source
		})
		if at < 0 {
			continue
		}
		image, err := s.noticeImage(records, evidence.Target(picture.owner, picture.slot), picture, document)
		if err != nil {
			s.declareLostNoticePicture(err)
			continue
		}
		rows[at].Images = append(rows[at].Images, image)
	}
	return nil
}

func (s *Source) declareLostNoticePicture(err error) {
	if s.diagnostics != nil {
		s.diagnostics.Add("notice.picture_unavailable",
			fmt.Sprintf("a picture of a notice at the head or foot of a page is not shown (%v)", err), nil)
	}
}

// noticePictures are the image items of the boxes all of whose text is page decoration, each with the decoration of the
// glyph that follows it in its box, else of the one before it.
func noticePictures(records []map[string]any, glyphs []frontpage.DecorationGlyph) []noticePicture {
	type boxPage struct{ owner, page int64 }
	boxes := map[int64][]boxPage{}
	printed := map[boxPage][]frontpage.DecorationGlyph{}
	for _, glyph := range glyphs {
		if glyph.Owner <= 0 || !glyph.HasCandidate {
			continue
		}
		key := boxPage{glyph.Owner, glyph.Page}
		if _, seen := printed[key]; !seen {
			boxes[glyph.Owner] = append(boxes[glyph.Owner], key)
		}
		printed[key] = append(printed[key], glyph)
	}
	var found []noticePicture
	for _, record := range records {
		owner, _ := record["owner"].(int64)
		if record["kind"] != "flow_candidate" || boxes[owner] == nil {
			continue
		}
		items, _ := record["items"].([]any)
		for _, box := range boxes[owner] {
			for _, picture := range boxPictures(items, printed[box]) {
				picture.seq = record["seq"]
				found = append(found, picture)
			}
		}
	}
	return found
}

// boxPictures are the pictures of one box on one page; glyphs are the decoration glyphs the box printed there.
func boxPictures(items []any, glyphs []frontpage.DecorationGlyph) []noticePicture {
	excluded := map[int64]bool{}
	for _, glyph := range glyphs {
		excluded[glyph.Slot] = true
	}
	var found []noticePicture
	for index, value := range items {
		item, _ := value.(map[string]any)
		slot := int64(index + 1)
		switch item["type"] {
		case "text":
			if text, _ := item["text"].(string); strings.TrimSpace(text) != "" && !excluded[slot] {
				return nil
			}
		case "image":
			near := nearestGlyph(glyphs, slot)
			at := decorationPlace{near.Page, near.Candidate, near.Source}
			found = append(found, noticePicture{at: at, owner: near.Owner, slot: slot, item: item})
		}
	}
	return found
}

func nearestGlyph(glyphs []frontpage.DecorationGlyph, slot int64) frontpage.DecorationGlyph {
	ordered := slices.SortedStableFunc(slices.Values(glyphs), func(a, b frontpage.DecorationGlyph) int { return cmp.Compare(a.Slot, b.Slot) })
	after := slices.IndexFunc(ordered, func(glyph frontpage.DecorationGlyph) bool { return glyph.Slot > slot })
	if after < 0 {
		return ordered[len(ordered)-1]
	}
	return ordered[after]
}

// noticeImage binds one picture to its file, adds that file to the document's assets and gives the picture its name:
// the author's alternative, else, for a linked picture, what the address it leads to is.
func (s *Source) noticeImage(records []map[string]any, href string, picture noticePicture,
	document *paperdoc.Document) (_ frontpage.DecorationImage, err error) {
	defer stagefail.Recover(&err)
	span, err := media.NewGraphics(records).Image(media.DecodeImageItem(picture.item), picture.seq, true)
	if err != nil {
		return frontpage.DecorationImage{}, err
	}
	record := span.Record()
	inventory, err := assets.ReadInventory(map[string]any{
		"blocks": []any{map[string]any{"content": []any{record}}}, "notes": map[string]any{"notes": []any{}},
	}, func(name string) ([]byte, error) {
		return s.readArtifact(fmt.Sprintf("%s/working/%s", s.adapter, name))
	})
	if err != nil {
		return frontpage.DecorationImage{}, err
	}
	image := frontpage.DecorationImage{Asset: fmt.Sprint(record["sha256"]), Href: href}
	image.Source, _ = record["filename"].(string)
	image.WidthSP, _ = record["width_sp"].(int64)
	image.HeightSP, _ = record["height_sp"].(int64)
	image.Placement, _ = record["placement"].(map[string]any)
	image.DepthSP, _ = record["depth_sp"].(int64)
	if description, ok := sourcealt.Read(records).For(span.Use); ok {
		image.Alt = description.Alt
	}
	if image.Alt == "" {
		image.Alt = targetName(href)
	}
	addNoticeAssets(document, inventory)
	return image, nil
}

// targetName names a linked picture that has no alternative of its own by the address it leads to.
func targetName(href string) string {
	_, path, licensed := strings.Cut(href, "://creativecommons.org/")
	if licensed && (strings.HasPrefix(path, "licenses/") || strings.HasPrefix(path, "publicdomain/")) {
		return "Creative Commons licence"
	}
	return href
}

// addNoticeAssets joins the pictures' assets to the document's: a source the body shows as well gains the placement.
func addNoticeAssets(document *paperdoc.Document, added *mediamodel.Inventory) {
	if document.Assets == nil {
		document.Assets = &mediamodel.Inventory{}
	}
	held := document.Assets
	held.Status = added.Status
	if held.Items == nil {
		held.Items = map[string]map[string]any{}
	}
	for digest, item := range added.Items {
		if item["schema_version"] == mediamodel.MediaVersion {
			document.SchemaVersion, document.Profile = "paper-0.2", "paper-reading-diagnostic-v2"
		}
		old, present := held.Items[digest]
		if !present {
			held.Items[digest] = item
			continue
		}
		for _, field := range []string{"placements", "representations"} {
			kept, _ := old[field].(map[string]any)
			more, _ := item[field].(map[string]any)
			if kept != nil {
				maps.Copy(kept, more)
			}
		}
	}
}
