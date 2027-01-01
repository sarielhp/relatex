package pdftag

import (
	"fmt"
	"strconv"
)

// structureElement is the set of fields written into a structure element's dictionary.
type structureElement struct {
	role       string
	parent     string
	namespace  string
	kids       pdfArray
	references pdfArray
	alt        string
	title      string
	language   string
	files      []string
	attributes pdfDict
}

func (e *structureElement) dictionary() pdfDict {
	dict := pdfDict{
		"/Type": pdfStringValue("/StructElem"), "/S": pdfStringValue("/" + e.role),
		"/P": pdfStringValue(e.parent), "/NS": pdfStringValue(e.namespace), "/K": clonePDFValue(e.kids),
	}
	if len(e.references) != 0 {
		dict["/Ref"] = clonePDFValue(e.references)
	}
	if e.alt != "" {
		dict["/Alt"] = pdfStringValue(e.alt)
	}
	if e.title != "" {
		dict["/T"] = pdfStringValue(e.title)
	}
	if e.language != "" {
		dict["/Lang"] = pdfStringValue(e.language)
	}
	if len(e.files) != 0 {
		files := make(pdfArray, len(e.files))
		for i, ref := range e.files {
			files[i] = pdfStringValue(ref)
		}
		dict["/AF"] = files
	}
	if e.attributes != nil {
		dict["/A"] = clonePDFDict(e.attributes)
	}
	return dict
}

// reference is the marked-content reference for a page's MCID.
func (m mcr) reference(page string) pdfDict {
	return pdfDict{"/Type": pdfStringValue("/MCR"), "/Pg": pdfStringValue(page), "/MCID": pdfInt(m.mcid)}
}

// objectReference links a structure element to an annotation on a page.
type objectReference struct {
	object string
	page   string
	key    int // the annotation's StructParent
}

func (r *objectReference) dictionary() pdfDict {
	dict := pdfDict{"/Type": pdfStringValue("/OBJR"), "/Obj": pdfStringValue(r.object)}
	if r.page != "" {
		dict["/Pg"] = pdfStringValue(r.page)
	}
	return dict
}

// structureRecord is the part of a written structure dictionary used by the reading check.
type structureRecord struct {
	kind string
	role string
	kids pdfValue
	page string
	mcid int
}

func readStructureRecord(dict pdfDict) (structureRecord, error) {
	record := structureRecord{
		kind: dict.text("/Type"), role: dict.text("/S"), kids: dict["/K"],
		page: dict.text("/Pg"),
	}
	if record.kind == "/MCR" {
		id, ok := structureMCID(dict["/MCID"])
		if !ok {
			return record, fmt.Errorf("invalid /MCID %v in marked-content reference on page %q", dict["/MCID"], record.page)
		}
		record.mcid = id
	}
	return record, nil
}

func structureMCID(value pdfValue) (int, bool) {
	switch id := value.(type) {
	case pdfInt:
		return int(id), id >= 0
	case pdfNumber:
		parsed, err := strconv.Atoi(string(id))
		return parsed, err == nil && parsed >= 0
	default:
		return 0, false
	}
}
