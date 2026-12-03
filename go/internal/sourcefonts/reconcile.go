package sourcefonts

import (
	"github.com/sarielhp/relatex/internal/fontmodel"
	"github.com/sarielhp/relatex/internal/schema"
)

// SourceRecords holds the collector's source-font declarations.
type SourceRecords []sourceObservation

type sourceObservation struct {
	Name                                       string
	HasName                                    bool
	Filename                                   any
	Font, Size, Format, PostScript, Parameters observedValue
}

// observedValue retains the distinction between a missing field and a printed null.
type observedValue struct {
	value   any
	present bool
}

func captureField(record map[string]any, key string) observedValue {
	value, present := record[key]
	return observedValue{fontmodel.CloneValue(value), present}
}

func sourceObservationOf(record map[string]any) sourceObservation {
	name, hasName := record["font_name"].(string)
	return sourceObservation{
		Name: name, HasName: hasName, Filename: fontmodel.CloneValue(record["filename"]), Font: captureField(record, "font"), Size: captureField(record, "size_sp"),
		Format: captureField(record, "format"), PostScript: captureField(record, "psname"), Parameters: captureField(record, "parameters"),
	}
}

// ReadSources selects the source-font declarations in collector order.
func ReadSources(records []map[string]any) SourceRecords {
	var sources SourceRecords
	for _, record := range records {
		if record["kind"] == "font" && record["type"] == "source" {
			sources = append(sources, sourceObservationOf(record))
		}
	}
	return sources
}

func (observation sourceObservation) evidence(file bool) map[string]any {
	record := map[string]any{"font_name": observation.Name}
	add := func(key string, field observedValue) {
		if field.present {
			record[key] = fontmodel.CloneValue(field.value)
		}
	}
	add("font", observation.Font)
	add("size_sp", observation.Size)
	add("parameters", observation.Parameters)
	if file {
		add("format", observation.Format)
		add("psname", observation.PostScript)
	}
	return record
}

// Report is the font inventory bound to the ordinary PDF.
type Report struct {
	pdfSHA256 string
	items     []fontDescriptor
}

type fontDescriptor struct {
	name, origin, generic, cssFamily string
	families                         []string
	postScript, postScripts, scales  observedValue
	file                             *LinkedFontSpec
}

// Map encodes the report for the document, omitting it when there was no styled text.
func (r *Report) Map() map[string]any {
	if r == nil {
		return nil
	}
	items := make([]any, len(r.items))
	for i, item := range r.items {
		items[i] = item.toMap()
	}
	return map[string]any{"status": Version, "qualified": false, "pdf_sha256": r.pdfSHA256, "items": items}
}

func (d fontDescriptor) toMap() map[string]any {
	families := make([]any, len(d.families))
	for i, family := range d.families {
		families[i] = family
	}
	item := map[string]any{"font_name": d.name, "origin": d.origin, "generic": d.generic, "families": families}
	for key, field := range map[string]observedValue{"postscript_name": d.postScript, "postscript_names": d.postScripts, "scales": d.scales} {
		if field.present {
			item[key] = fontmodel.CloneValue(field.value)
		}
	}
	if d.file != nil {
		item["file"], item["css_family"] = d.file.Map(), d.cssFamily
	}
	return item
}

// Evidence holds the font record and the directory containing its files.
type Evidence struct {
	Fonts     *Report
	Directory string
}

// CaptureSources binds the collector font declarations and returns capture refusals.
func CaptureSources(pdf string, document map[string]any, sources SourceRecords, working, root string) (_ Evidence, err error) {
	defer schema.Recover(&err)
	fonts, directory := capture(pdf, document, sources, working, root)
	return Evidence{Fonts: fonts, Directory: directory}, nil
}
