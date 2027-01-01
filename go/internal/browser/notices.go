package browser

import (
	"regexp"
	"strings"

	"github.com/sarielhp/relatex/internal/figures"
	"github.com/sarielhp/relatex/internal/frontpage"
	"github.com/sarielhp/relatex/internal/htmlkit"
)

// The notices of the first printed page (decision 016, amendments 2 and 3): what they link and picture is either an
// address or a DOI printed as itself, or exactly what the document records of that page's decorations, in order. The
// copyright block stands in the footer (.print-foot), the other notices in the banner.

var (
	noticeAddress = regexp.MustCompile(`^https?://\S+$`)
	noticeDOI     = regexp.MustCompile(`^10\.\d{4,9}/\S+$`)
)

const copyrightNotice = "acmart-copyright"

type recordedLink struct{ href, text string }

type recordedPicture struct {
	href, alt, src, width, height string
}

// recordedNotices are the links and pictures the document records for one block of the page, foot or banner.
type recordedNotices struct {
	links    []recordedLink
	pictures []recordedPicture
}

func recordedOf(document paperView, foot bool) recordedNotices {
	var recorded recordedNotices
	var displayed map[string]string
	for _, row := range frontpage.PreviewDecorationRecords(frontpage.DecorationRecords(document.record)) {
		if row.Page != 1 || (row.Source == copyrightNotice) != foot {
			continue
		}
		characters := []rune(row.Text)
		for _, link := range row.Links {
			if link.Start >= 0 && link.Start < link.End && link.End <= int64(len(characters)) {
				text := strings.Join(strings.Fields(string(characters[link.Start:link.End])), " ")
				recorded.links = append(recorded.links, recordedLink{link.Href, text})
			}
		}
		for _, image := range row.Images {
			if displayed == nil {
				displayed, _ = figures.Plan(document.resourceRoot, document.record)
			}
			span := map[string]any{"type": "image", "asset": image.Asset}
			if image.Placement != nil {
				span["placement"] = image.Placement
			}
			recorded.pictures = append(recorded.pictures, recordedPicture{image.Href, image.Alt,
				htmlkit.FigurePath(displayed, document.record, span), toS(image.WidthSP), toS(image.HeightSP)})
		}
	}
	return recorded
}

// verifyNotices checks the links and pictures of the notices, the banner's and the footer's each in their order.
func verifyNotices(links, pictures []any, document paperView) {
	for _, foot := range []bool{false, true} {
		recorded := recordedOf(document, foot)
		verifyNoticePictures(ofBlock(pictures, foot), recorded.pictures)
		verifyNoticeLinks(ofBlock(links, foot), recorded)
	}
}

func ofBlock(rows []any, foot bool) []map[string]any {
	found := []map[string]any{}
	for _, one := range rows {
		if row := asMap(one); (row["foot"] == true) == foot {
			found = append(found, row)
		}
	}
	return found
}

// verifyNoticePictures accepts a picture only as the next recorded ones give it.
func verifyNoticePictures(shown []map[string]any, recorded []recordedPicture) {
	next := 0
	for _, picture := range shown {
		href, _ := picture["href"].(string)
		seen := recordedPicture{href, toS(picture["alt"]), toS(picture["src"]), toS(picture["width"]), toS(picture["height"])}
		for next < len(recorded) && recorded[next] != seen {
			next++
		}
		if next == len(recorded) || picture["visible"] != true || picture["complete"] != true {
			fail("Notices of the first page with a wrong picture: %v", picture["src"])
		}
		next++
	}
}

// verifyNoticeLinks checks the links of the notices: each leads to the address or the DOI it prints, or is the next
// recorded link with its words, or holds one recorded picture and leads where that picture leads.
func verifyNoticeLinks(links []map[string]any, recorded recordedNotices) {
	next := 0
	for _, link := range links {
		printed, _ := link["text"].(string)
		shown := link["visible"] == true && link["rel"] == "noopener noreferrer"
		var accepted bool
		switch {
		case link["picture"] == true:
			accepted = printed == "" && leadsToPicture(link["href"], recorded.pictures)
		default:
			at := findLink(recorded.links[next:], link["href"], printed)
			if at >= 0 {
				next += at + 1
			}
			accepted = at >= 0 || leadsWhereItPrints(link["href"], printed)
		}
		if !shown || !accepted {
			fail("Notices of the first page with a wrong link: %v", link["text"])
		}
	}
}

func findLink(recorded []recordedLink, href any, printed string) int {
	for index, link := range recorded {
		if href == link.href && printed == link.text {
			return index
		}
	}
	return -1
}

func leadsToPicture(href any, recorded []recordedPicture) bool {
	for _, picture := range recorded {
		if picture.href != "" && href == picture.href {
			return true
		}
	}
	return false
}

func leadsWhereItPrints(href any, printed string) bool {
	if noticeDOI.MatchString(printed) {
		return href == "https://doi.org/"+printed
	}
	return href == printed && noticeAddress.MatchString(printed)
}

// noticeResources are the files of the notices' pictures, and the number of those pictures the page shows: each was
// matched with the document's record by verifyNotices.
func noticeResources(inventory *domSnapshot, document paperView) (paths []string, shown int) {
	observed, _ := inventory.frontmatter.raw.(map[string]any)
	pictures, _ := observed["notice_images"].([]any)
	if len(pictures) == 0 {
		return nil, 0
	}
	for _, foot := range []bool{false, true} {
		for _, picture := range recordedOf(document, foot).pictures {
			paths = append(paths, picture.src)
		}
	}
	return paths, len(pictures)
}
