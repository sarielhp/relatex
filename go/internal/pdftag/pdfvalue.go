package pdftag

import (
	"encoding/json"
	"maps"
	"slices"
)

// pdfValue is the set of values in a qpdf PDF object. A nil value is PDF null.
// Names, strings and references retain their qpdf spelling.
type pdfValue interface{ pdfValue() }

type (
	pdfDict        map[string]pdfValue
	pdfArray       []pdfValue
	pdfStringValue string
	pdfNumber      json.Number
	pdfBool        bool
	pdfInt         int
	pdfReal        float64
)

func (pdfDict) pdfValue()        {}
func (pdfArray) pdfValue()       {}
func (pdfStringValue) pdfValue() {}
func (pdfNumber) pdfValue()      {}
func (pdfBool) pdfValue()        {}
func (pdfInt) pdfValue()         {}
func (pdfReal) pdfValue()        {}

func (n pdfNumber) MarshalJSON() ([]byte, error) { return json.Marshal(json.Number(n)) }

func (d pdfDict) text(key string) string { return textOf(d[key]) }

func textOf(value pdfValue) string {
	text, _ := value.(pdfStringValue)
	return string(text)
}

func numberOf(value pdfValue) float64 {
	number, ok := value.(pdfNumber)
	if !ok {
		return 0
	}
	parsed, _ := json.Number(number).Float64()
	return parsed
}

// copyDict makes a dictionary for editing, sharing children that the caller only reads.
func copyDict(dict pdfDict) pdfDict {
	if dict == nil {
		return pdfDict{}
	}
	return maps.Clone(dict)
}

// clonePDFValue snapshots a value crossing the PDF object's ownership boundary.
func clonePDFValue(value pdfValue) pdfValue {
	switch v := value.(type) {
	case pdfDict:
		return clonePDFDict(v)
	case pdfArray:
		out := slices.Clone(v)
		for i, child := range v {
			out[i] = clonePDFValue(child)
		}
		return out
	default:
		return value
	}
}

func clonePDFDict(dict pdfDict) pdfDict {
	out := maps.Clone(dict)
	for key, child := range dict {
		out[key] = clonePDFValue(child)
	}
	return out
}

// pdfValueEqual is scalar equality for entries of an optional-content group list.
func pdfValueEqual(a, b pdfValue) bool {
	switch a.(type) {
	case pdfDict, pdfArray:
		return false
	default:
		return a == b
	}
}

// invalidPDFValue carries a malformed value supplied by the font repair Store to the encoder.
type invalidPDFValue struct{ cause error }

func (invalidPDFValue) pdfValue() {}

func (v invalidPDFValue) MarshalJSON() ([]byte, error) {
	return nil, v.cause
}
