package papersource

import (
	"strconv"

	"github.com/sarielhp/relatex/internal/media"
	"github.com/sarielhp/relatex/internal/reading"
)

// overlayPictures gives the reading the glyph map's account of the pictures, by which a .pdf_t drawing and
// the labels over it are one figure.
func (s *Source) overlayPictures(input *reading.StreamInput) error {
	pictures := input.Pictures()
	if _, ok := s.manifest[s.streamPath+".glyphs.jsonl"]; !ok || pictures == nil || !pictures.Overlaid() {
		return nil
	}
	sheets := map[string]media.Sheet{}
	_, err := s.eachGlyphPage(func(page glyphMapPage) (bool, error) {
		sheet := media.Sheet{Height: page.Height, Frames: page.Pictures, Lettered: map[string]bool{}}
		for _, context := range page.Glyphs.Picture {
			if context > 0 {
				sheet.Lettered[strconv.FormatInt(context, 10)] = true
			}
		}
		sheets[strconv.Itoa(page.Page)] = sheet
		return true, nil
	})
	if err != nil {
		return err
	}
	pictures.Overlay(sheets)
	return nil
}
