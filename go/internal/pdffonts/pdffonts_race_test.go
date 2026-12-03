package pdffonts

import (
	"encoding/binary"
	"errors"
	"sync"
	"testing"
)

// trueTypeMaxp is the table directory of a font with one maxp table and glyphs glyphs in it.
func trueTypeMaxp(glyphs uint16) []byte {
	data := make([]byte, 34)
	copy(data[0:4], "true")
	binary.BigEndian.PutUint16(data[4:], 1)
	copy(data[12:16], "maxp")
	binary.BigEndian.PutUint32(data[20:], 28)
	binary.BigEndian.PutUint32(data[24:], 6)
	copy(data[28:32], []byte{0, 1, 0, 0})
	binary.BigEndian.PutUint16(data[32:], glyphs)
	return data
}

// TestNamedEncodingIsACopy: each caller gets its own map, unknown names are nil, and a change to
// one reading cannot corrupt the next.
func TestNamedEncodingIsACopy(t *testing.T) {
	for _, name := range []string{"/StandardEncoding", "/WinAnsiEncoding", "/MacRomanEncoding"} {
		first := NamedEncoding(name)
		if first == nil || first[0x41] != "A" || first[0x20] != "space" {
			t.Fatalf("%s: %v", name, first)
		}
		first[0x41] = "CORRUPTED"
		if again := NamedEncoding(name); again[0x41] != "A" {
			t.Errorf("%s was corrupted by a caller: %q", name, again[0x41])
		}
	}
	for _, name := range []string{"", "WinAnsiEncoding", "/Unknown", "/winsansencoding"} {
		if encoding := NamedEncoding(name); encoding != nil {
			t.Errorf("NamedEncoding(%q) = %v, want nil", name, encoding)
		}
	}
}

// TestMalformedFontTables: short, truncated and lying programs are errors, never panics.
func TestMalformedFontTables(t *testing.T) {
	for _, data := range [][]byte{nil, {}, []byte("true"), trueTypeMaxp(3)[:20]} {
		if font, err := ParseTrueType(data); err == nil || font != nil {
			t.Errorf("ParseTrueType(%q) = %+v, %v", data, font, err)
		}
	}
	if font, err := ParseTrueType(trueTypeMaxp(5)); err != nil || font.Glyph != 5 {
		t.Errorf("a maxp table = %+v, %v", font, err)
	}
	for _, data := range [][]byte{nil, {}, []byte("not a cff program"), {1}} {
		if encoding, err := ParseCFFEncoding(data); err == nil || encoding != nil {
			t.Errorf("ParseCFFEncoding(%q) = %v, %v", data, encoding, err)
		}
	}
	if mapped, width := ReadCMap(""); len(mapped) != 0 || width != 1 {
		t.Errorf("an empty CMap = %v, width %d", mapped, width)
	}
	if mapped, _ := ReadCMap("1 begincodespacerange <00> <FF> endcodespacerange\n1 beginbfchar\n<41>\nendbfchar\n"); len(mapped) != 0 {
		t.Errorf("a truncated bfchar mapped %v", mapped)
	}
	for _, value := range []string{"", "0000", "FEFF", "FFFE", "F8F3", "D835DC00", "DB80DC00", "00410000"} {
		_ = Unusable(value)
	}
	if Unusable("0041") || !Unusable("DB80DC00") {
		t.Error("Unusable disagreed with the PDF/UA rule")
	}
}

// TestFontReadersConcurrently: decoding, writing and copying encodings are read-only or local, so
// concurrent readers agree and never share a map.
func TestFontReadersConcurrently(t *testing.T) {
	const cmap = "1 begincodespacerange <0000> <FFFF> endcodespacerange\n1 beginbfchar\n<0041> <0042>\nendbfchar\n"
	if mapped, width := ReadCMap(cmap); width != 2 || mapped[0x41] != "0042" {
		t.Fatalf("CMap = %v, width %d", mapped, width)
	}
	if roundTrip, _ := ReadCMap(WriteCMap(map[int]string{0x41: "0042"}, 1)); roundTrip[0x41] != "0042" {
		t.Fatalf("CMap round trip = %v", roundTrip)
	}

	errs := make(chan error, 8)
	var wait sync.WaitGroup
	for range 8 {
		wait.Go(func() {
			for range 50 {
				encoding := NamedEncoding("/WinAnsiEncoding")
				if encoding[0x41] != "A" {
					errs <- errors.New("encoding changed")
					return
				}
				encoding[0x41] = "CORRUPTED"
				if NamedEncoding("/WinAnsiEncoding")[0x41] != "A" {
					errs <- errors.New("encoding copy is shared")
					return
				}
				if mapped, width := ReadCMap(cmap); width != 2 || mapped[0x41] != "0042" {
					errs <- errors.New("CMap changed")
					return
				}
				if font, err := ParseTrueType(trueTypeMaxp(5)); err != nil || font.Glyph != 5 {
					errs <- errors.New("TrueType changed")
					return
				}
				if _, err := ParseCFFEncoding([]byte("broken")); err == nil {
					errs <- errors.New("a broken CFF program parsed")
					return
				}
			}
		})
	}
	wait.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}
