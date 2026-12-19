package pdfpaint

import (
	"bytes"
	"encoding/json"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/fontbinding"
	"github.com/sarielhp/relatex/internal/paintmodel"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// FontEvidence records the bindings written to fonts.json and to the table proof.
type FontEvidence struct { //nolint:recvcheck // Value receiver on MarshalJSON satisfies json.Marshaler; UnmarshalJSON and records use *FontEvidence.
	PDFSHA256     string
	Bindings      map[string]FontBinding
	schemaVersion *string // nil for newly constructed evidence
	bindingsNull  bool
}

// fontEvidenceJSON keeps an omitted bindings field distinct from an explicit null.
type fontEvidenceJSON struct {
	SchemaVersion *string                 `json:"schema_version"`
	PDFSHA256     string                  `json:"pdf_sha256"`
	Bindings      *map[string]FontBinding `json:"bindings,omitempty"`
}

func (e FontEvidence) version() string { //nolint:recvcheck // Value receiver paired with MarshalJSON.
	if e.schemaVersion != nil {
		return *e.schemaVersion
	}
	return paintmodel.TableFontsVersion
}

// MarshalJSON encodes the font evidence preserving schema version and bindings presence.
func (e FontEvidence) MarshalJSON() ([]byte, error) { //nolint:recvcheck // Non-pointer FontEvidence must satisfy json.Marshaler.
	wire := fontEvidenceJSON{SchemaVersion: new(e.version()), PDFSHA256: e.PDFSHA256}
	if e.Bindings != nil || e.bindingsNull {
		wire.Bindings = &e.Bindings
	}
	return json.Marshal(wire)
}

// UnmarshalJSON decodes font evidence while distinguishing omitted and null bindings.
func (e *FontEvidence) UnmarshalJSON(data []byte) error {
	// An omitted field leaves the pointer alone. A JSON null clears it.
	wire := fontEvidenceJSON{SchemaVersion: new(string), Bindings: new(map[string]FontBinding)}
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	if wire.SchemaVersion == nil {
		return stagefail.Failure{Message: "Unsupported table font proof"}
	}
	*e = FontEvidence{PDFSHA256: wire.PDFSHA256, schemaVersion: wire.SchemaVersion, bindingsNull: wire.Bindings == nil}
	if wire.Bindings != nil {
		e.Bindings = *wire.Bindings
	}
	return nil
}

// FontBinding binds native slots to PDF faces, optionally through a source font.
type FontBinding struct {
	NativeFont string      `json:"native_font"`
	PDFFont    string      `json:"pdf_font"`
	Source     *FontSource `json:"source"`
	Faces      []FontFace  `json:"faces"`
	Slots      []string    `json:"slots"`
}

// UnmarshalJSON decodes a font binding and rejects JSON null entries.
func (b *FontBinding) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		return stagefail.Failure{Message: "expected an object, got <nil>"}
	}
	type binding FontBinding
	return json.Unmarshal(data, (*binding)(b))
}

// FontFace contains a Type 1 face and its qpdf encoding value. Direct bindings
// retain even encodings the slot resolver does not need to interpret.
type FontFace struct {
	Reference      string          `json:"reference"`
	PostScriptName string          `json:"postscript_name"`
	CMap           string          `json:"cmap"`
	Encoding       json.RawMessage `json:"encoding"`
}

// FontSource is the TeX source evidence produced by fontbinding.ResolveSlots.
type FontSource struct {
	FontName         string            `json:"font_name"`
	PostScriptName   string            `json:"postscript_name"`
	Format           *string           `json:"format,omitempty"`
	TFMPath          string            `json:"tfm_path"`
	TFMSHA256        string            `json:"tfm_sha256"`
	FullSourcePath   string            `json:"full_source_path"`
	FullSourceSHA256 string            `json:"full_source_sha256"`
	Dependencies     map[string]string `json:"dependencies"`
	SourceEncoding   map[string]string `json:"source_encoding"`
	VirtualPackets   map[string]string `json:"virtual_packets"`
	SlotMap          map[string]int64  `json:"slot_map"`
}

func resolveFontSource(font string, slots []int64, path string) *FontSource {
	record := fontbinding.New(nil).ResolveSlots(font, slots, path)
	var format *string
	if value, present := record["format"]; present {
		format = new(expectStr(value))
	}
	return &FontSource{
		PostScriptName:   expectStr(mapGet(record, "postscript_name")),
		FontName:         expectStr(mapGet(record, "font_name")),
		Format:           format,
		TFMPath:          expectStr(mapGet(record, "tfm_path")),
		TFMSHA256:        expectStr(mapGet(record, "tfm_sha256")),
		FullSourcePath:   expectStr(mapGet(record, "full_source_path")),
		FullSourceSHA256: expectStr(mapGet(record, "full_source_sha256")),
		Dependencies:     sourceFields(record, "dependencies", expectStr),
		SourceEncoding:   sourceFields(record, "source_encoding", expectStr),
		VirtualPackets:   sourceFields(record, "virtual_packets", expectStr),
		SlotMap:          sourceFields(record, "slot_map", expectInt),
	}
}

func sourceFields[T string | int64](record map[string]any, key string, read func(any) T) map[string]T {
	raw := expectMap(mapGet(record, key))
	if raw == nil {
		return nil
	}
	result := make(map[string]T, len(raw))
	for key, value := range raw {
		result[key] = read(value)
	}
	return result
}

func fieldMap[T string | int64](values map[string]T) map[string]any {
	if values == nil {
		return nil
	}
	result := make(map[string]any, len(values))
	for key, value := range values {
		result[key] = value
	}
	return result
}

func (s *FontSource) modelRecord() *paintmodel.FontSourceRecord {
	if s == nil {
		return nil
	}
	rec := &paintmodel.FontSourceRecord{}
	rec.FontName = s.FontName
	rec.PostScriptName = s.PostScriptName
	rec.Format = s.Format
	rec.TFMPath = s.TFMPath
	rec.TFMSHA256 = s.TFMSHA256
	rec.FullSourcePath = s.FullSourcePath
	rec.FullSourceSHA256 = s.FullSourceSHA256
	rec.Dependencies = s.Dependencies
	rec.SourceEncoding = s.SourceEncoding
	rec.VirtualPackets = s.VirtualPackets
	rec.SlotMap = s.SlotMap
	return rec
}

func (b FontBinding) modelRecord() paintmodel.FontBindingRecord {
	faces := make([]paintmodel.FontFaceRecord, len(b.Faces))
	for i, face := range b.Faces {
		faces[i] = paintmodel.FontFaceRecord{
			Reference: face.Reference, PostScriptName: face.PostScriptName,
			CMap: face.CMap, Encoding: face.Encoding,
		}
	}
	return paintmodel.FontBindingRecord{
		NativeFont: b.NativeFont, PDFFont: b.PDFFont,
		Source: b.Source.modelRecord(), Faces: faces, Slots: b.Slots,
	}
}

func (e *FontEvidence) modelRecord() paintmodel.FontProofRecord {
	bindings := make(map[string]paintmodel.FontBindingRecord, len(e.Bindings))
	for name, binding := range e.Bindings {
		bindings[name] = binding.modelRecord()
	}
	return paintmodel.FontProofRecord{
		SchemaVersion: e.version(), PDFSHA256: e.PDFSHA256, Bindings: bindings,
	}
}

func (s *FontSource) record() any {
	if s == nil {
		return nil
	}
	record := map[string]any{
		"font_name": s.FontName, "postscript_name": s.PostScriptName,
		"tfm_path": s.TFMPath, "tfm_sha256": s.TFMSHA256,
		"full_source_path": s.FullSourcePath, "full_source_sha256": s.FullSourceSHA256,
		"dependencies": fieldMap(s.Dependencies), "source_encoding": fieldMap(s.SourceEncoding),
		"virtual_packets": fieldMap(s.VirtualPackets), "slot_map": fieldMap(s.SlotMap),
	}
	if s.Format != nil {
		record["format"] = *s.Format
	}
	return record
}

// recordArray keeps nil and empty slices distinct at the JSON boundary.
func recordArray[T any](items []T) []any {
	if items == nil {
		return nil
	}
	return make([]any, len(items))
}

func (b FontBinding) record() (map[string]any, error) {
	faces := recordArray(b.Faces)
	for i, face := range b.Faces {
		var encoding any
		if face.Encoding != nil {
			value, err := canonjson.Decode(bytes.NewReader(face.Encoding))
			if err != nil {
				return nil, err
			}
			encoding = value
		}
		faces[i] = map[string]any{"reference": face.Reference, "postscript_name": face.PostScriptName, "cmap": face.CMap, "encoding": encoding}
	}
	slots := recordArray(b.Slots)
	for i, slot := range b.Slots {
		slots[i] = slot
	}
	return map[string]any{"native_font": b.NativeFont, "pdf_font": b.PDFFont, "faces": faces, "source": b.Source.record(), "slots": slots}, nil
}

// records projects slot texts only for the document proof. The separate font
// evidence file is validated against the native glyphs before it is written.
func (e *FontEvidence) records(includeEncodings bool) (map[string]any, map[string]any, error) {
	if e == nil || (e.Bindings == nil && !e.bindingsNull) {
		return nil, nil, stagefail.Failure{Message: `key not found: "bindings"`, Lookup: true}
	}
	if e.Bindings == nil {
		return nil, nil, stagefail.Failure{Message: "expected an object, got <nil>"}
	}
	bindings := make(map[string]any, len(e.Bindings))
	encodings := make(map[string]any, len(e.Bindings))
	for name, binding := range e.Bindings {
		record, err := binding.record()
		if err != nil {
			return nil, nil, err
		}
		bindings[name] = record
		if includeEncodings {
			slots, err := paintmodel.FontBindingEncodingTyped(binding.modelRecord())
			if err != nil {
				return nil, nil, err
			}
			encodings[name] = fieldMap(slots)
		}
	}
	return map[string]any{"schema_version": e.version(), "pdf_sha256": e.PDFSHA256, "bindings": bindings}, encodings, nil
}

func finalizeFontProof(e *FontEvidence, glyphs []paintmodel.NativeGlyphInput, path string) (*FontEvidence, paintmodel.FontProof, error) {
	if e == nil || (e.Bindings == nil && !e.bindingsNull) {
		return nil, paintmodel.FontProof{}, stagefail.Failure{Message: `key not found: "bindings"`, Lookup: true}
	}
	if e.Bindings == nil {
		return nil, paintmodel.FontProof{}, stagefail.Failure{Message: "expected an object, got <nil>"}
	}
	proof, err := paintmodel.ReadFontsTyped(e.modelRecord(), glyphs)
	if err != nil {
		return nil, paintmodel.FontProof{}, err
	}
	record, _, err := e.records(false)
	if err != nil {
		return nil, paintmodel.FontProof{}, err
	}
	fontbinding.WriteJSON(path, record)
	return e, proof, nil
}

func (b FontBinding) validate() error {
	return paintmodel.ValidateFontBindingTyped(b.modelRecord())
}
