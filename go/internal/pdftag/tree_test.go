package pdftag

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestPageKeepsContentsWhenRewriteFails(t *testing.T) {
	streams := pdfArray{pdfStringValue("4 0 R"), pdfStringValue("5 0 R")}
	for _, tc := range []struct {
		name     string
		contents pdfValue
	}{
		{"direct", streams},
		{"indirect", pdfStringValue("6 0 R")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file := &pdfFile{objects: qpdfObjects{"obj:6 0 R": {value: streams}}, patch: qpdfObjects{}}
			w := &treeWriter{file: file}
			w.page(0, page{ref: "3 0 R", dict: pdfDict{"/Contents": tc.contents}}, pageResult{failure: "unreadable page"})
			if got := file.refDict("3 0 R")["/Contents"]; !reflect.DeepEqual(got, tc.contents) || len(file.patch) != 1 {
				t.Fatalf("/Contents = %v, patched objects = %v", got, file.patch)
			}
		})
	}
}

func TestPageRewriteKeepsStreamDictionaryEntries(t *testing.T) {
	const first, second = "4 0 R", "5 0 R"
	file := &pdfFile{objects: qpdfObjects{}, patch: qpdfObjects{}}
	for _, ref := range []string{first, second} {
		stream := testStream([]byte("original"))
		stream.stream.Dict = pdfDict{"/Vendor": pdfStringValue("u:" + ref), "/Filter": pdfStringValue("/FlateDecode"),
			"/DecodeParms": pdfDict{}, "/Length": pdfInt(8)}
		file.objects[objectKey(ref)] = stream
	}
	w := &treeWriter{file: file}
	p := page{ref: "3 0 R", dict: pdfDict{"/Contents": pdfArray{pdfStringValue(first), pdfStringValue(second)}}}
	w.page(0, p, pageResult{content: []byte("rewritten")})
	if got := file.refDict(p.ref).text("/Contents"); got != first {
		t.Fatalf("/Contents = %q, want %q", got, first)
	}
	for ref, want := range map[string]string{first: "rewritten", second: ""} {
		dict := file.refDict(ref)
		if dict.text("/Vendor") != "u:"+ref || len(dict) != 1 {
			t.Errorf("%s stream dictionary = %v", ref, dict)
		}
		if data, err := file.streamData(ref); err != nil || string(data) != want {
			t.Errorf("%s stream = %q, %v, want %q", ref, data, err, want)
		}
	}
}

func TestCatalogPreservesMarkInfoEntries(t *testing.T) {
	const catalog, markInfo = "1 0 R", "2 0 R"
	for _, indirect := range []bool{false, true} {
		name := "direct"
		if indirect {
			name = "indirect"
		}
		t.Run(name, func(t *testing.T) {
			original := pdfDict{"/Marked": pdfBool(false), "/UserProperties": pdfBool(true), "/Vendor": pdfStringValue("u:value")}
			file := &pdfFile{objects: qpdfObjects{"trailer": {value: pdfDict{"/Root": pdfStringValue(catalog)}}}, maxID: 2, patch: qpdfObjects{}}
			var value pdfValue = original
			if indirect {
				value = pdfStringValue(markInfo)
				file.objects[objectKey(markInfo)] = qpdfObject{value: original}
			}
			file.objects[objectKey(catalog)] = qpdfObject{value: pdfDict{"/MarkInfo": value}}
			w := &treeWriter{file: file}
			w.catalog("10 0 R")
			got := file.refDict(catalog)["/MarkInfo"]
			if indirect && textOf(got) != markInfo {
				t.Errorf("/MarkInfo reference changed to %v", got)
			}
			want := pdfDict{"/Marked": pdfBool(true), "/UserProperties": pdfBool(true), "/Vendor": pdfStringValue("u:value")}
			if dict := file.dict(got); !reflect.DeepEqual(dict, want) || original["/Marked"] != pdfBool(false) {
				t.Errorf("/MarkInfo = %v, source = %v", dict, original)
			}
		})
	}
}

func TestOrderCheckReadsOnlyValidMCIDs(t *testing.T) {
	const pageRef = "6 0 R"
	for _, tc := range []struct {
		name string
		id   pdfValue
		want string
	}{
		{"absent", nil, ""},
		{"null", nil, ""},
		{"negative int", pdfInt(-1), ""},
		{"negative number", pdfNumber("-1"), ""},
		{"fraction", pdfNumber("7.5"), ""},
		{"overflow", pdfNumber("9223372036854775808"), ""},
		{"string", pdfStringValue("7"), ""},
		{"zero", pdfNumber("0"), "zero"},
		{"parsed", pdfNumber("7"), "seven"},
		{"generated", pdfInt(7), "seven"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mark := pdfDict{"/Type": pdfStringValue("/MCR"), "/Pg": pdfStringValue(pageRef)}
			if tc.name != "absent" {
				mark["/MCID"] = tc.id
			}
			link := pdfDict{"/S": pdfStringValue("/Link"), "/K": pdfArray{mark}}
			tree := pdfDict{"/S": pdfStringValue("/P"), "/K": pdfArray{link}}
			reader := &treeReader{file: &pdfFile{}, pageIndex: map[string]int{pageRef: 1},
				texts: map[int]map[int]readText{1: {0: {plain: "zero"}, 7: {plain: "seven"}}}}
			err := reader.walk(tree, 0)
			if tc.want == "" {
				if err == nil || !strings.Contains(err.Error(), "invalid /MCID") || len(reader.found) != 0 {
					t.Fatalf("order read = %v, %v, want an invalid /MCID failure", reader.found, err)
				}
				return
			}
			if err != nil || len(reader.found) != 1 || reader.found[0].text.plain != tc.want {
				t.Fatalf("order read = %v, %v, want %q", reader.found, err, tc.want)
			}
		})
	}
}

func TestStructureElementDictionaryOwnsKidsAndAttributes(t *testing.T) {
	child := pdfDict{"/MCID": pdfInt(7)}
	attributes := pdfDict{"/Rows": pdfArray{pdfInt(2)}}
	element := structureElement{kids: pdfArray{child}, attributes: attributes}
	dict := element.dictionary()
	kids := dict["/K"].(pdfArray)
	kids[0].(pdfDict)["/MCID"] = pdfInt(1)
	kids[0] = nil
	attr := dict["/A"].(pdfDict)
	attr["/Rows"].(pdfArray)[0] = pdfInt(1)
	delete(attr, "/Rows")
	if !reflect.DeepEqual(element.kids, pdfArray{pdfDict{"/MCID": pdfInt(7)}}) ||
		!reflect.DeepEqual(element.attributes, pdfDict{"/Rows": pdfArray{pdfInt(2)}}) {
		t.Fatalf("structure element changed: %+v", element)
	}
}

// TestAFormulaInALink: a formula between two pieces of a link's text is the Link's, one before or behind it is not.
func TestAFormulaInALink(t *testing.T) {
	piece := func(role string, places ...int) *selem {
		element := &selem{role: role, leaf: role}
		for _, at := range places {
			element.mcrs = append(element.mcrs, mcr{page: 1, first: at})
		}
		return element
	}
	link, raised, before, behind := piece("Link", 10, 14), piece("Formula", 12), piece("Formula", 5), piece("Formula", 20)
	host := piece("P", 1, 18)
	host.kids = []*selem{link, before, raised, behind}
	order(host)
	if !slices.Equal(host.kids, []*selem{before, link, behind}) || !slices.Equal(link.kids, []*selem{raised}) {
		t.Errorf("the host has %d elements, the link %d", len(host.kids), len(link.kids))
	}
}
