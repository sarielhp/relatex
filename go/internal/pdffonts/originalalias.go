package pdffonts

// originalAliases name the installed face a figure's font name stands for when the foundry itself
// says the two names are one font. Adobe's own alias table maps the weight-less family name of
// Adobe's Chinese Std fonts to their one face (AdobeSongStd-Light is the Regular of Adobe Song Std:
// no other version exists), so a figure that calls it "AdobeSongStd" means that program. An alias
// only finds the file; every glyph is still identified by its CID or outline in it, never by name.
var originalAliases = map[string]string{
	"adobesongstd":     "AdobeSongStd-Light",
	"adobefangsongstd": "AdobeFangsongStd-Regular",
	"adobeheitistd":    "AdobeHeitiStd-Regular",
	"adobekaitistd":    "AdobeKaitiStd-Regular",
}
