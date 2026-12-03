package pdftag

import (
	"encoding/json"
	"fmt"

	"github.com/sarielhp/relatex/internal/pdffonts"
)

// fontStore adapts the font repair package's dictionaries to the tagger's PDF objects.
type fontStore struct{ file *pdfFile }

func (s fontStore) Resolve(value any) any {
	return fontValue(s.file.resolve(pdfValueFromJSON(value)))
}

func (s fontStore) StreamData(ref string) ([]byte, error) {
	return s.file.streamData(ref)
}

func (s fontStore) Set(ref string, value pdffonts.Dictionary) {
	s.file.set(ref, pdfDictFromJSON(value))
}

func (s fontStore) Add(value pdffonts.Dictionary) string {
	return s.file.add(pdfDictFromJSON(value))
}

func (s fontStore) AddStream(dict pdffonts.Dictionary, data []byte) string {
	return s.file.addStream(pdfDictFromJSON(dict), data)
}

func (s fontStore) SetStream(ref string, dict pdffonts.Dictionary, data []byte) {
	s.file.setStream(ref, pdfDictFromJSON(dict), data)
}

func pdfDictFromJSON(fields pdffonts.Dictionary) pdfDict {
	if fields == nil {
		return nil
	}
	dict := make(pdfDict, len(fields))
	for key, value := range fields {
		dict[key] = pdfValueFromJSON(value)
	}
	return dict
}

func pdfValueFromJSON(value any) pdfValue {
	switch v := value.(type) {
	case nil:
		return nil
	case string:
		return pdfStringValue(v)
	case json.Number:
		return pdfNumber(v)
	case bool:
		return pdfBool(v)
	case int:
		return pdfInt(v)
	case float64:
		return pdfReal(v)
	case pdffonts.Dictionary:
		return pdfDictFromJSON(v)
	case []any:
		if v == nil {
			return pdfArray(nil)
		}
		array := make(pdfArray, len(v))
		for i, child := range v {
			array[i] = pdfValueFromJSON(child)
		}
		return array
	default:
		return normalizeFontValue(v)
	}
}

func normalizeFontValue(value any) pdfValue {
	data, err := json.Marshal(value)
	if err != nil {
		return invalidPDFValue{cause: fmt.Errorf("encode font store value: %w", err)}
	}
	decoded, err := decodePDFValue(data)
	if err != nil {
		return invalidPDFValue{cause: err}
	}
	return decoded
}

func fontValue(value pdfValue) any {
	switch v := value.(type) {
	case pdfDict:
		if v == nil {
			return pdffonts.Dictionary(nil)
		}
		fields := make(pdffonts.Dictionary, len(v))
		for key, child := range v {
			field := fontValue(child)
			if err, ok := field.(error); ok {
				return fmt.Errorf("font store field %s: %w", key, err)
			}
			fields[key] = field
		}
		return fields
	case pdfArray:
		if v == nil {
			return []any(nil)
		}
		array := make([]any, len(v))
		for i, child := range v {
			item := fontValue(child)
			if err, ok := item.(error); ok {
				return fmt.Errorf("font store item %d: %w", i, err)
			}
			array[i] = item
		}
		return array
	case pdfStringValue:
		return string(v)
	case pdfNumber:
		return json.Number(v)
	case pdfBool:
		return bool(v)
	case pdfInt:
		return int(v)
	case pdfReal:
		return float64(v)
	case invalidPDFValue:
		return v.cause
	default:
		return nil
	}
}
