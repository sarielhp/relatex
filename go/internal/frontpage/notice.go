package frontpage

import (
	"regexp"
	"slices"

	"github.com/sarielhp/relatex/internal/links"
	"github.com/sarielhp/relatex/internal/mediamodel"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// What a page decoration links and shows beside its text (decision 016, amendment 3): the license notice of an ACM
// paper is a link, and the badge before it a linked picture.

var (
	noticeTarget = regexp.MustCompile(`\Ahttps?://[^\s<>"]+\z`)
	assetDigest  = regexp.MustCompile(`\A[0-9a-f]{64}\z`)
)

const largestSP = 1<<30 - 1

// DecorationLink is a link of a decoration's text: the characters from Start up to End, and where they lead.
type DecorationLink struct {
	Start, End int64
	Href       string
	Invalid    bool
}

// DecorationImage is a picture a decoration prints: the asset in document.json, its printed size, its accessible name,
// the link around it, and the source file and placement its figure file comes from.
type DecorationImage struct {
	Asset, Alt, Href, Source   string
	WidthSP, HeightSP, DepthSP int64
	Placement                  map[string]any
	Invalid                    bool
}

// NoticeTarget reports whether href is an address a notice may link: a web address that names a host and no user.
func NoticeTarget(href string) bool {
	if !noticeTarget.MatchString(href) {
		return false
	}
	reason, err := links.SafeHref(href)
	return err == nil && reason == ""
}

// itemPlace is a flow item: its owner and its place among the owner's items, from 1.
type itemPlace struct{ owner, slot int64 }

// itemLink is the executed link a flow item lies in.
type itemLink struct {
	id   int64
	href string
}

// decodeItemLinks maps each flow item inside a followable web link to it.
func decodeItemLinks(records []map[string]any) (_ map[itemPlace]itemLink, err error) {
	defer stagefail.Recover(&err)
	rows := []map[string]any{}
	for _, row := range records {
		if row["kind"] == "external_link" && row["type"] == "definition" {
			rows = append(rows, row)
		}
	}
	targets := map[int64]string{}
	for id, row := range links.Definitions(rows) {
		href, _ := row["href"].(string)
		if _, unsupported := row["unsupported"]; !unsupported && NoticeTarget(href) {
			targets[id] = href
		}
	}
	found := map[itemPlace]itemLink{}
	for _, row := range records {
		if row["kind"] == "flow_candidate" {
			addItemLinks(found, row, targets)
		}
	}
	return found, nil
}

func addItemLinks(found map[itemPlace]itemLink, row map[string]any, targets map[int64]string) {
	owner, owned := row["owner"].(int64)
	items, _ := row["items"].([]any)
	if !owned {
		return
	}
	for index, value := range items {
		item, _ := value.(map[string]any)
		id, linked := item["external_link"].(int64)
		if href, followable := targets[id]; linked && followable {
			found[itemPlace{owner, int64(index + 1)}] = itemLink{id, href}
		}
	}
}

// decorationLinks are the links of the glyphs of one decoration, as ranges of characters of its text. A glyph the text
// does not spell as such is left unlinked.
func decorationLinks(text string, observed []DecorationGlyph, targets map[itemPlace]itemLink) []DecorationLink {
	characters := []rune(text)
	cursor, last := 0, int64(0)
	var found []DecorationLink
	for _, glyph := range observed {
		label := []rune(glyph.Text)
		at := runeIndex(characters, label, cursor)
		if at < 0 || len(label) == 0 {
			continue
		}
		cursor = at + len(label)
		link, linked := targets[itemPlace{glyph.Owner, glyph.Slot}]
		switch {
		case !linked:
			last = 0
		case link.id == last:
			found[len(found)-1].End = int64(cursor)
		default:
			found = append(found, DecorationLink{Start: int64(at), End: int64(cursor), Href: link.href})
			last = link.id
		}
	}
	return found
}

func validateNoticeMedia(row Decoration) error {
	length, end := int64(len([]rune(row.Text))), int64(0)
	for _, link := range row.Links {
		if link.Invalid || link.Start < end || link.End <= link.Start || link.End > length || !NoticeTarget(link.Href) {
			return failError("Invalid page-decoration link")
		}
		end = link.End
	}
	if slices.ContainsFunc(row.Images, func(image DecorationImage) bool { return !validImage(image) }) {
		return failError("Invalid page-decoration picture")
	}
	return nil
}

func validImage(image DecorationImage) bool {
	sized := image.WidthSP >= 1 && image.WidthSP <= largestSP && image.HeightSP >= 1 && image.HeightSP <= largestSP
	return !image.Invalid && sized && assetDigest.MatchString(image.Asset) &&
		(image.Href == "" || NoticeTarget(image.Href)) &&
		(image.Source == "" || mediamodel.SafeSourcePath(image.Source)) &&
		(image.Href == "" || image.Alt != "")
}

func decodeDecorationLinks(value any, strict bool) []DecorationLink {
	list, ok := value.([]any)
	if !ok || len(list) == 0 {
		return []DecorationLink{{Invalid: true}}
	}
	out := make([]DecorationLink, len(list))
	for index, item := range list {
		row, _ := item.(map[string]any)
		start, started := row["start"].(int64)
		end, ended := row["end"].(int64)
		href, named := row["href"].(string)
		exact := matchKeys(row, []string{"end", "href", "start"}) && started && ended && named
		out[index] = DecorationLink{Start: start, End: end, Href: href, Invalid: strict && !exact}
	}
	return out
}

func decodeDecorationImages(value any, strict bool) []DecorationImage {
	list, ok := value.([]any)
	if !ok || len(list) == 0 {
		return []DecorationImage{{Invalid: true}}
	}
	out := make([]DecorationImage, len(list))
	for index, item := range list {
		row, _ := item.(map[string]any)
		out[index] = decodeDecorationImage(row, strict)
	}
	return out
}

func decodeDecorationImage(row map[string]any, strict bool) DecorationImage {
	var image DecorationImage
	texts := map[string]*string{"asset": &image.Asset, "alt": &image.Alt, "href": &image.Href, "source": &image.Source}
	numbers := map[string]*int64{"width_sp": &image.WidthSP, "height_sp": &image.HeightSP, "depth_sp": &image.DepthSP}
	exact := true
	for key, value := range row {
		var typed bool
		switch {
		case texts[key] != nil:
			*texts[key], typed = value.(string)
		case numbers[key] != nil:
			*numbers[key], typed = value.(int64)
		case key == "placement":
			image.Placement, typed = value.(map[string]any)
		}
		exact = exact && typed
	}
	for _, key := range []string{"asset", "alt", "width_sp", "height_sp"} {
		_, present := row[key]
		exact = exact && present
	}
	_, deep := row["depth_sp"]
	image.Invalid = strict && (!exact || deep != (image.Placement != nil))
	return image
}

func decorationImageMap(image DecorationImage) map[string]any {
	m := map[string]any{"asset": image.Asset, "alt": image.Alt, "width_sp": image.WidthSP, "height_sp": image.HeightSP}
	if image.Href != "" {
		m["href"] = image.Href
	}
	if image.Source != "" {
		m["source"] = image.Source
	}
	if image.Placement != nil {
		m["placement"], m["depth_sp"] = image.Placement, image.DepthSP
	}
	return m
}

func addNoticeMedia(m map[string]any, dec Decoration) {
	rows := []any{}
	for _, link := range dec.Links {
		rows = append(rows, map[string]any{"start": link.Start, "end": link.End, "href": link.Href})
	}
	if len(rows) > 0 {
		m["links"] = rows
	}
	pictures := []any{}
	for _, image := range dec.Images {
		pictures = append(pictures, decorationImageMap(image))
	}
	if len(pictures) > 0 {
		m["images"] = pictures
	}
}

// Target is the web address the flow item (owner, slot) links to, "" when it links none.
func (e DecorationEvidence) Target(owner, slot int64) string {
	return e.items[itemPlace{owner, slot}].href
}
