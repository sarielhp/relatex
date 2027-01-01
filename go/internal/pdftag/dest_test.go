package pdftag

import (
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

func destinationFixture(rotation pdfNumber) *destResolver {
	file := &pdfFile{objects: qpdfObjects{
		"trailer":   {value: pdfDict{"/Root": pdfStringValue("1 0 R")}},
		"obj:1 0 R": {value: pdfDict{}},
		"obj:4 0 R": {value: pdfNumber("192")},
	}, patch: qpdfObjects{}}
	p := page{ref: "3 0 R", dict: pdfDict{"/Rotate": rotation}}
	refs, places := map[*selem]string{}, &elementPlaces{parents: map[*selem]*selem{}, spots: map[int][]spot{}}
	for ref, top := range map[string]float64{"10 0 R": 50, "11 0 R": 350, "12 0 R": 620} {
		element := &selem{role: "P"}
		refs[element] = ref
		places.spots[1] = append(places.spots[1], spot{element: element, box: bounds{0, top, 612, top + 10}})
	}
	return &destResolver{known: func(string, string) knownTarget { return knownTarget{} },
		w:         &treeWriter{file: file, pages: []page{p}, refs: refs},
		pageIndex: map[string]int{p.ref: 0},
		places:    places,
	}
}

// The original visual target stays intact. Its structure destination uses
// the displayed top, including zero coordinates and rotated user space.
func TestStructureDestinationCoordinates(t *testing.T) {
	const first, middle, last = "10 0 R", "11 0 R", "12 0 R"
	for _, tc := range []struct {
		name   string
		rotate pdfNumber
		tail   pdfArray
		want   string
	}{
		{"fit", "0", pdfArray{pdfStringValue("/Fit")}, first},
		{"horizontal", "0", pdfArray{pdfStringValue("/FitH"), pdfNumber("192")}, last},
		{"bounding horizontal", "0", pdfArray{pdfStringValue("/FitBH"), pdfNumber("492")}, middle},
		{"indirect coordinate", "0", pdfArray{pdfStringValue("/FitH"), pdfStringValue("4 0 R")}, last},
		{"top zero", "0", pdfArray{pdfStringValue("/XYZ"), nil, pdfNumber("0"), nil}, last},
		{"top null", "0", pdfArray{pdfStringValue("/XYZ"), pdfNumber("0"), nil, nil}, first},
		{"rectangle", "0", pdfArray{pdfStringValue("/FitR"), pdfNumber("10"), pdfNumber("110"), pdfNumber("520"), pdfNumber("492")}, middle},
		{"reversed y", "180", pdfArray{pdfStringValue("/FitH"), pdfNumber("590")}, last},
		{"rotated rectangle", "180", pdfArray{pdfStringValue("/FitR"), pdfNumber("10"), pdfNumber("90"), pdfNumber("500"), pdfNumber("600")}, middle},
		{"rotated left", "90", pdfArray{pdfStringValue("/XYZ"), pdfNumber("320"), nil, nil}, middle},
		{"rotated null left", "270", pdfArray{pdfStringValue("/XYZ"), nil, pdfNumber("190"), nil}, first},
		{"rotated horizontal", "270", pdfArray{pdfStringValue("/FitH"), pdfNumber("100")}, first},
		{"vertical", "90", pdfArray{pdfStringValue("/FitV"), pdfNumber("560")}, last},
		{"bounding vertical", "270", pdfArray{pdfStringValue("/FitBV"), pdfNumber("0")}, last},
		{"no displayed height", "0", pdfArray{pdfStringValue("/FitV"), pdfNumber("560")}, first},
		{"short rectangle", "0", pdfArray{pdfStringValue("/FitR"), pdfNumber("1")}, first},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := destinationFixture(tc.rotate)
			dest := append(pdfArray{pdfStringValue("3 0 R")}, tc.tail...)
			link := pdfDict{"/Dest": dest}
			if !r.retarget("", link) {
				t.Fatal("unresolved destination")
			}
			action := r.w.file.dict(link["/A"])
			want := append(pdfArray{pdfStringValue(tc.want)}, tc.tail...)
			if !reflect.DeepEqual(action["/SD"], want) || !reflect.DeepEqual(action["/D"], dest) {
				t.Errorf("got %v, want structure destination %v and visual destination %v", action, want, dest)
			}
		})
	}
}

func TestNamedStructureDestination(t *testing.T) {
	r := destinationFixture("0")
	target := pdfArray{pdfStringValue("3 0 R"), pdfStringValue("/FitH"), pdfNumber("192")}
	r.w.file.set("1 0 R", pdfDict{"/Dests": pdfDict{"/note": pdfDict{"/D": target}}})
	action := pdfDict{"/S": pdfStringValue("/GoTo"), "/D": pdfStringValue("/note")}
	item := pdfDict{"/A": action}
	if !r.retarget("", item) {
		t.Fatal("named destination not found")
	}
	updated := r.w.file.dict(item["/A"])
	if updated.text("/D") != "/note" || !reflect.DeepEqual(updated["/SD"], pdfArray{pdfStringValue("12 0 R"), target[1], target[2]}) {
		t.Fatal(updated)
	}
	uri := pdfDict{"/A": pdfDict{"/S": pdfStringValue("/URI"), "/URI": pdfStringValue("u:https://example.org")}}
	if r.retarget("", uri) || r.w.file.dict(uri["/A"])["/SD"] != nil {
		t.Fatal("changed an external action")
	}
}

func TestStructureDestinationsSurvivePDFWrite(t *testing.T) {
	qpdf, err := exec.LookPath("qpdf")
	if err != nil {
		t.Skip("qpdf not installed")
	}
	dir := t.TempDir()
	path := writeObjectFixture(t, qpdf, dir, []string{
		"<< /Type /Catalog /Pages 2 0 R /Outlines 4 0 R /OpenAction [3 0 R /FitH 192] /StructTreeRoot 7 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Annots [6 0 R] >>",
		"<< /Type /Outlines /First 5 0 R /Last 5 0 R /Count 1 >>",
		"<< /Title (Lower) /Parent 4 0 R /Dest [3 0 R /FitR 10 120 460 192] >>",
		"<< /Type /Annot /Subtype /Link /Rect [20 700 60 730] /A << /S /GoTo /D [3 0 R /XYZ 0 0 null] >> >>",
		"<< /Type /StructTreeRoot /K [8 0 R 9 0 R] >>",
		"<< /Type /StructElem /S /H1 /P 7 0 R >>",
		"<< /Type /StructElem /S /H2 /P 7 0 R >>",
	})
	file, err := readPDF(qpdf, path)
	if err != nil {
		t.Fatal(err)
	}
	pages := file.pages()
	catalog := file.refDict(file.root())
	structure := file.dict(catalog["/StructTreeRoot"])
	kids := file.array(structure["/K"])
	first := &selem{role: "H1", leaf: "first"}
	second := &selem{role: "H2", leaf: "second"}
	root := &selem{kids: []*selem{first, second}}
	writer := &treeWriter{file: file, pages: pages,
		refs:     map[*selem]string{first: textOf(kids[0]), second: textOf(kids[1])},
		linkRefs: []string{textOf(file.array(pages[0].dict["/Annots"])[0])},
		t: &tagger{prepared: []*prepared{{number: 1, items: []item{{kind: kindShow, count: 2, points: 10}}, mapper: &glyphMapper{mapping: []int{0, 1}}}},
			painted: map[int][]paintedGlyph{1: {{baseline: [2]float64{50, 50}}, {baseline: [2]float64{50, 620}}}},
			binding: &binding{leafOf: map[glyphRef]string{{1, 0}: "first", {1, 1}: "second"}},
			builder: &builder{doc: &document{}, leaves: map[string]*selem{"first": first, "second": second}}},
	}
	writer.destinations(root)
	output := filepath.Join(dir, "links.pdf")
	if warnings, err := file.write(output, filepath.Join(dir, "navigation")); err != nil || warnings != "" {
		t.Fatalf("PDF write: %v %s", err, warnings)
	}
	checkPDFTargets(t, qpdf, output)
}

func checkPDFTargets(t *testing.T, qpdf, output string) {
	t.Helper()
	file, err := readPDF(qpdf, output)
	if err != nil {
		t.Fatal(err)
	}
	catalog := file.refDict(file.root())
	outline := file.dict(file.dict(catalog["/Outlines"])["/First"])
	p := file.pages()[0]
	link := file.dict(file.array(p.dict["/Annots"])[0])
	for mode, value := range map[string]pdfValue{"/FitH": catalog["/OpenAction"], "/FitR": outline["/A"], "/XYZ": link["/A"]} {
		action := file.dict(value)
		visual, structure := file.array(action["/D"]), file.array(action["/SD"])
		if len(visual) < 2 || textOf(visual[0]) != p.ref || textOf(visual[1]) != mode ||
			len(structure) < 2 || !reflect.DeepEqual(visual[1:], structure[1:]) || file.dict(structure[0]).text("/S") != "/H2" {
			t.Errorf("%s destination: %v", mode, action)
		}
	}
}

func TestDestinationUsesInheritedRotationAndCrop(t *testing.T) {
	r := destinationFixture("0")
	file := r.w.file
	file.set("1 0 R", pdfDict{"/Pages": pdfStringValue("2 0 R")})
	file.set("2 0 R", pdfDict{"/Kids": pdfArray{pdfStringValue("3 0 R")}, "/Rotate": pdfNumber("90"),
		"/CropBox": pdfArray{pdfNumber("100"), pdfNumber("0"), pdfNumber("800"), pdfNumber("700")}})
	file.set("3 0 R", pdfDict{"/Type": pdfStringValue("/Page")})
	r.w.pages = file.pages()
	// x=400 is 300 points down after cropping and rotation, before the middle heading.
	got := r.element(pdfArray{pdfStringValue("3 0 R"), pdfStringValue("/FitV"), pdfNumber("400")}, knownTarget{})
	if len(got) == 0 || textOf(got[0]) != "11 0 R" {
		t.Fatalf("wrong heading in inherited frame: %v", got)
	}
}
