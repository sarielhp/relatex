package pagetext

import (
	"regexp"
	"strings"
)

// The fonts of tipa hold phonetic letters at the places of capitals, digits, signs and accented letters. The PDF calls them by those: \textipa{Q@} prints
// ʕə and is copied as Q@ (papers6/0369). The letters are those of the table in tipa's manual, appendix A.
var phoneticFont = regexp.MustCompile(`^(?:TeX-)?[tx]ipa`)

var phoneticLetters = strings.NewReplacer(
	"SS", "ƿ", // before the letter S: the first pair that fits is taken
	"\"", "ˈ", "0", "ʉ", "1", "ɨ", "2", "ʌ", "3", "ɜ", "4", "ɥ", "5", "ɐ", "6", "ɒ", "7", "ɤ", "8", "ɵ", "9", "ɘ", ":", "ː", ";", "ˑ",
	"@", "ə", "A", "ɑ", "B", "β", "C", "ɕ", "D", "ð", "E", "ɛ", "F", "ɸ", "G", "ɣ", "H", "ɦ", "I", "ɪ", "J", "ʝ", "K", "ʁ", "L", "ʎ",
	"M", "ɱ", "N", "ŋ", "O", "ɔ", "P", "ʔ", "Q", "ʕ", "R", "ɾ", "S", "ʃ", "T", "θ", "U", "ʊ", "V", "ʋ", "W", "ɯ", "X", "χ", "Y", "ʏ",
	"Z", "ʒ", "\\", "ʽ", "^", "˺", "_", "˹", "g", "ɡ", "{", "ǁ", "|", "ǀ", "}", "ǂ", "~", "˞", "\u00ad", "ˌ",
	// The places from 128 on have the names of accented letters.
	"Š", "|", "Ş", "‖", "Ť", "ꜜ", "Ţ", "ꜛ", "Ű", "↗", "Ů", "↘", "ă", "ƀ", "ą", "đ", "ć", "ȡ", "č", "ᶑ", "ď", "ᴇ", "ě", "g", "ę", "ɿ",
	"ğ", "ʅ", "ĺ", "ᴊ", "ľ", "ʞ", "ł", "ƚ", "ń", "λ", "ň", "ƛ", "ő", "ȵ", "ř", "ω", "š", "ʆ", "ş", "ƫ", "ť", "ȶ", "ţ", "ʦ", "ű", "ʮ",
	"ů", "ʯ", "ÿ", "ʓ", "ź", "ƹ", "ž", "ь", "ż", "ъ", "ĳ", "ˀ", "¡", "˂", "¿", "˃", "À", "ᴀ", "Á", "ƈ", "Â", "ʗ", "Ã", "ʤ", "Ä", "ɚ",
	"Å", "ʚ", "Æ", "ɞ", "Ç", "ɝ", "È", "ɤ", "É", "ʛ", "Ê", "ɧ", "Ë", "ʜ", "Ì", "ɩ", "Í", "ɟ", "Î", "ƙ", "Ï", "ʟ", "Ð", "ɮ", "Ñ", "ɷ",
	"Ò", "ƥ", "Ó", "ʠ", "Ô", "ɼ", "Õ", "ɺ", "Ö", "ƭ", "Œ", "ɶ", "Ø", "ʇ", "Ù", "ʧ", "Ú", "ᴜ", "Û", "ʖ", "Ü", "ʡ", "Ý", "ʢ",
	"à", "ʙ", "á", "ɓ", "â", "ɗ", "ã", "ɖ", "ä", "ɠ", "å", "ɢ", "è", "ħ", "é", "ɟ", "ê", "ʄ", "ë", "ɫ", "ì", "ɬ", "í", "ɭ", "î", "ɰ",
	"ï", "ɳ", "ð", "ɴ", "ñ", "ɲ", "ò", "ʘ", "ó", "ɽ", "ô", "ɹ", "õ", "ɻ", "ö", "ʀ", "ù", "ʂ", "ú", "ʈ", "û", "ʍ", "ü", "ʐ", "ý", "ʑ",
	"ß", "ƕ")

// The signs of LaTeX's symbol font of 1986, \Box and its neighbours, have no names, and the PDF calls those at the places of digits and signs
// by them: the box at the end of a proof is copied as 2 (papers/0182).
var (
	latexSigns  = regexp.MustCompile(`^LASYB?\d+$`)
	signsOfLasy = strings.NewReplacer("0", "℧", "1", "⋈", "2", "□", "3", "◇", ";", "⇝", "<", "⊏", "=", "⊐")
)

// phonetic is the letter or the sign a font paints for the character the PDF names.
func phonetic(font, char string) string {
	switch {
	case phoneticFont.MatchString(font):
		return phoneticLetters.Replace(char)
	case latexSigns.MatchString(font):
		return signsOfLasy.Replace(char)
	}
	return char
}
