package pdftag

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

type qpdfHeader struct {
	Version int `json:"jsonversion"`
	MaxID   int `json:"maxobjectid"`
}

type qpdfObjects map[string]qpdfObject

// qpdfObject holds either a stream or a value, including an explicit PDF null.
type qpdfObject struct {
	value  pdfValue
	stream *qpdfStream
}

type qpdfStream struct {
	// Keep these fields in the lexical order previously used by the patch encoder.
	Data     *string `json:"data,omitempty"`
	DataFile *string `json:"datafile,omitempty"`
	Dict     pdfDict `json:"dict"`
}

func (o qpdfObject) clone() qpdfObject {
	if o.stream == nil {
		return qpdfObject{value: clonePDFValue(o.value)}
	}
	return qpdfObject{stream: &qpdfStream{
		Data: copyStreamString(o.stream.Data), DataFile: copyStreamString(o.stream.DataFile),
		Dict: clonePDFDict(o.stream.Dict),
	}}
}

func copyStreamString(value *string) *string {
	if value == nil {
		return nil
	}
	return new(*value)
}

func (s *qpdfStream) dictionary() pdfDict {
	if s == nil {
		return nil
	}
	return s.Dict
}

func (s *qpdfStream) encodedData() string {
	if s == nil || s.Data == nil {
		return ""
	}
	return *s.Data
}

func (o qpdfObject) dictionary() pdfDict {
	dict, _ := o.value.(pdfDict)
	return dict
}

func (o qpdfObject) MarshalJSON() ([]byte, error) {
	if o.stream != nil {
		return json.Marshal(struct {
			Stream *qpdfStream `json:"stream"`
		}{o.stream})
	}
	return json.Marshal(struct {
		Value pdfValue `json:"value"`
	}{o.value})
}

func (o *qpdfObject) UnmarshalJSON(data []byte) error {
	var wire struct {
		Value  json.RawMessage `json:"value"`
		Stream qpdfStream      `json:"stream"`
	}
	if err := json.Unmarshal(data, &wire); err != nil {
		return fmt.Errorf("decode qpdf object: %w", err)
	}
	switch {
	case wire.Stream.Dict != nil && wire.Value == nil:
		*o = qpdfObject{stream: &wire.Stream}
	case wire.Value != nil && wire.Stream.Dict == nil:
		value, err := decodePDFValue(wire.Value)
		if err != nil {
			return err
		}
		*o = qpdfObject{value: value}
	default:
		return errors.New("qpdf object must contain either value or stream")
	}
	return nil
}

func (s *qpdfStream) UnmarshalJSON(data []byte) error {
	var wire struct {
		Data     streamString    `json:"data"`
		DataFile streamString    `json:"datafile"`
		Dict     json.RawMessage `json:"dict"`
	}
	if err := json.Unmarshal(data, &wire); err != nil {
		return fmt.Errorf("decode qpdf stream: %w", err)
	}
	if wire.Dict == nil {
		return errors.New("qpdf stream has no dict")
	}
	value, err := decodePDFValue(wire.Dict)
	if err != nil {
		return fmt.Errorf("decode qpdf stream dictionary: %w", err)
	}
	dict, ok := value.(pdfDict)
	if !ok {
		return errors.New("qpdf stream dict must be a dictionary")
	}
	if wire.Data.text != nil && wire.DataFile.text != nil {
		return errors.New("qpdf stream has both data and datafile")
	}
	*s = qpdfStream{Dict: dict, Data: wire.Data.text, DataFile: wire.DataFile.text}
	return nil
}

// streamString distinguishes absent stream data from an empty string and rejects JSON null.
type streamString struct{ text *string }

func (s *streamString) UnmarshalJSON(data []byte) error {
	if err := json.Unmarshal(data, &s.text); err != nil {
		return fmt.Errorf("decode qpdf stream data: %w", err)
	}
	if s.text == nil {
		return errors.New("qpdf stream data must be a string")
	}
	return nil
}

// decodePDFValue reads a JSON value within an already framed qpdf object.
func decodePDFValue(data json.RawMessage) (pdfValue, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var value any
	if err := dec.Decode(&value); err != nil {
		return nil, fmt.Errorf("decode pdf value: %w", err)
	}
	return pdfValueFromJSON(value), nil
}

func decodeQPDF(data []byte) (qpdfHeader, qpdfObjects, error) {
	var packet struct {
		Qpdf []json.RawMessage `json:"qpdf"`
	}
	var header qpdfHeader
	if err := json.Unmarshal(data, &packet); err != nil {
		return header, nil, fmt.Errorf("decode qpdf output: %w", err)
	}
	if len(packet.Qpdf) != 2 {
		return header, nil, errors.New("qpdf output must contain a header and objects")
	}
	if err := json.Unmarshal(packet.Qpdf[0], &header); err != nil {
		return header, nil, fmt.Errorf("decode qpdf header: %w", err)
	}
	if header.Version != 2 || header.MaxID < 0 {
		return header, nil, fmt.Errorf("invalid qpdf header (version %d, maximum object id %d)", header.Version, header.MaxID)
	}
	objects, err := decodeQPDFObjects(packet.Qpdf[1])
	for key := range objects {
		header.MaxID = max(header.MaxID, objectNumber(key))
	}
	return header, objects, err
}

func decodeQPDFObjects(data json.RawMessage) (qpdfObjects, error) {
	var objects qpdfObjects
	if err := json.Unmarshal(data, &objects); err != nil {
		return nil, fmt.Errorf("decode qpdf objects: %w", err)
	}
	if objects == nil {
		return nil, errors.New("qpdf objects must be a dictionary")
	}
	for key, object := range objects {
		if key != "trailer" && !validObjectKey(key) {
			return nil, fmt.Errorf("invalid qpdf object key %q", key)
		}
		if key == "trailer" && object.dictionary() == nil {
			return nil, errors.New("qpdf trailer must hold a dictionary")
		}
	}
	return objects, nil
}

func validObjectKey(key string) bool {
	if !strings.HasPrefix(key, "obj:") {
		return false
	}
	number, rest, _ := strings.Cut(key[len("obj:"):], " ")
	generation, suffix, _ := strings.Cut(rest, " ")
	id, numberErr := strconv.ParseUint(number, 10, strconv.IntSize-1)
	_, generationErr := strconv.ParseUint(generation, 10, strconv.IntSize-1)
	return suffix == "R" && numberErr == nil && id > 0 && generationErr == nil
}
