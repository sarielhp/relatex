package pdftag

import (
	"reflect"
	"testing"
)

func TestFigureFontsReadsTheFormsFontsAndCreator(t *testing.T) {
	collection := append([]byte("ttcf\x00\x01\x00\x00"), []byte("the rest of a fake collection")...)
	file := &pdfFile{
		objects: qpdfObjects{
			objectKey("10 0 R"): qpdfObject{value: pdfDict{
				"/Subtype": pdfStringValue("/Form"), "/PTEX.InfoDict": pdfStringValue("11 0 R"),
				"/Resources": pdfDict{"/Font": pdfDict{"/F1": pdfStringValue("12 0 R")}}}},
			objectKey("11 0 R"): qpdfObject{value: pdfDict{"/Creator": pdfStringValue("b:feff005700500053")}},
			objectKey("12 0 R"): qpdfObject{value: pdfDict{
				"/Type": pdfStringValue("/Font"), "/Subtype": pdfStringValue("/Type0"), "/BaseFont": pdfStringValue("/ABCDEF+Fake"),
				"/DescendantFonts": pdfArray{pdfStringValue("13 0 R")}}},
			objectKey("13 0 R"): qpdfObject{value: pdfDict{
				"/Type": pdfStringValue("/Font"), "/Subtype": pdfStringValue("/CIDFontType2"), "/BaseFont": pdfStringValue("/ABCDEF+Fake"),
				"/FontDescriptor": pdfStringValue("14 0 R")}},
			objectKey("14 0 R"): qpdfObject{value: pdfDict{
				"/Type": pdfStringValue("/FontDescriptor"), "/FontFile2": pdfStringValue("15 0 R")}},
			objectKey("15 0 R"): testStream(collection),
		},
		patch: qpdfObjects{},
	}
	tagger := &tagger{file: file, builder: &builder{sources: map[string]string{"fig": "Figures/f.pdf"}},
		prepared: []*prepared{{
			number: 1,
			items: []item{
				{kind: kindObject, xobject: "Form", ref: "10 0 R"},
				{kind: kindShow, font: "12 0 R"}, // a TeX font on the page itself
			},
			objects: map[int]string{0: "fig"},
		}}}
	want := []FigureFont{{Source: "Figures/f.pdf", Font: "ABCDEF+Fake", Creator: "WPS", Collection: true}}
	if got := tagger.figureFonts(); !reflect.DeepEqual(got, want) {
		t.Fatalf("figure fonts %+v, want %+v", got, want)
	}
}
