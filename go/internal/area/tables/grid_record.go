package tables

import (
	"maps"
	"reflect"

	"github.com/sarielhp/relatex/internal/fontmodel"
)

// recordFields retains extension fields, explicit nulls, and the presence of
// optional fields whose zero values would otherwise be omitted on output.
type recordFields struct {
	extra   map[string]any
	present map[string]bool
	// nulls records fields decoded from an explicit null. A field with an explicit
	// Has flag keeps its null here instead of in extra, so that clearing the flag
	// drops the field rather than replaying the original null.
	nulls map[string]bool
}

func (f *recordFields) recordExtras() *recordFields { return f }

type recordCodec struct {
	fields *recordFields
	record map[string]any
	read   bool
	// native marks a rich collector record whose numeric coordinates are preserved verbatim.
	native bool
}

type gridObject[T any] interface {
	*T
	recordExtras() *recordFields
	bindRecord(*recordCodec)
}

func decodeObject[T any, P gridObject[T]](raw map[string]any) P {
	obj := P(new(T))
	fields := obj.recordExtras()
	fields.extra = maps.Clone(raw)
	fields.present = make(map[string]bool)
	fields.nulls = make(map[string]bool)
	obj.bindRecord(&recordCodec{fields: fields, record: fields.extra, read: true})
	return obj
}

func encodeObject[T any, P gridObject[T]](obj P) map[string]any {
	fields := obj.recordExtras()
	record := maps.Clone(fields.extra)
	if record == nil {
		record = make(map[string]any)
	}
	obj.bindRecord(&recordCodec{fields: fields, record: record})
	return record
}

type wireType[T any] struct {
	decode func(any) T
	encode func(T) any
}

func objectType[T any, P gridObject[T]]() wireType[P] {
	return wireType[P]{
		decode: func(raw any) P { return decodeObject[T, P](asMap(raw)) },
		encode: func(obj P) any { return encodeObject(obj) },
	}
}

func arrayType[T any](item wireType[T]) wireType[[]T] {
	return wireType[[]T]{
		decode: func(raw any) []T { return mapArray(asList(raw), item.decode) },
		encode: func(values []T) any { return mapArray(values, item.encode) },
	}
}

func mapArray[T, U any](values []T, convert func(T) U) []U {
	result := make([]U, len(values))
	for i, value := range values {
		result[i] = convert(value)
	}
	return result
}

func scalarType[T any]() wireType[T] {
	return wireType[T]{
		decode: func(raw any) T { return requireType[T](raw, "the field's declared type") },
		encode: func(value T) any { return value },
	}
}

func field[T any](c *recordCodec, name string, dst *T, emit bool) {
	bindField(c, name, dst, emit, scalarType[T]())
}

func required[T any](c *recordCodec, name string, dst *T, wire wireType[T]) {
	if c.read && c.record[name] == nil {
		fail("missing or null table field %q", name)
	}
	bindField(c, name, dst, true, wire)
}

func bindField[T any](c *recordCodec, name string, dst *T, emit bool, wire wireType[T]) {
	if c.read {
		if raw := c.record[name]; raw != nil {
			*dst = wire.decode(raw)
			c.fields.present[name] = true
			delete(c.record, name)
		}
		return
	}
	if emit || c.fields.present[name] {
		c.record[name] = wire.encode(*dst)
	}
}

// bindFlagged binds an optional field whose explicit Has flag is authoritative on
// output: clearing the flag omits the field, even after decoding it, and a null
// decoded under a set flag stays null until the value is edited.
func bindFlagged[T any](c *recordCodec, name string, dst *T, emit bool, wire wireType[T]) {
	if c.read {
		raw, ok := c.record[name]
		if !ok {
			return
		}
		if raw == nil {
			c.fields.nulls[name] = true
		} else {
			*dst = wire.decode(raw)
			c.fields.present[name] = true
		}
		delete(c.record, name)
		return
	}
	if !emit {
		delete(c.record, name)
		return
	}
	if c.fields.nulls[name] && isZeroValue(*dst) {
		c.record[name] = nil
		return
	}
	c.record[name] = wire.encode(*dst)
}

func fieldFlagged[T any](c *recordCodec, name string, dst *T, emit bool) {
	bindFlagged(c, name, dst, emit, scalarType[T]())
}

// cloneRecord detaches a record at an ownership boundary and preserves canonical
// number types as well as null and empty containers.
func cloneRecord(record map[string]any) map[string]any {
	return requireType[map[string]any](cloneValue(record), "an object")
}

func cloneValue(value any) any {
	if value == nil {
		return nil
	}
	return fontmodel.CloneValue(value)
}

// cloneFields copies extension, presence and null bookkeeping at an ownership boundary.
func cloneFields(fields recordFields) recordFields {
	clone := recordFields{}
	if fields.extra != nil {
		clone.extra = cloneRecord(fields.extra)
	}
	if fields.present != nil {
		clone.present = maps.Clone(fields.present)
	}
	if fields.nulls != nil {
		clone.nulls = maps.Clone(fields.nulls)
	}
	return clone
}

func isZeroValue(value any) bool {
	return value == nil || reflect.ValueOf(value).IsZero()
}

func (c *recordCodec) hasField(name string) bool {
	if c.fields.present[name] || c.fields.nulls[name] {
		return true
	}
	_, extra := c.record[name]
	return extra
}

func pointerType[T any](value wireType[T]) wireType[*T] {
	return wireType[*T]{
		decode: func(raw any) *T {
			item := value.decode(raw)
			return &item
		},
		encode: func(item *T) any {
			if item == nil {
				return nil
			}
			return value.encode(*item)
		},
	}
}

func integerArrayType() wireType[[]any] { return arrayType(integerType()) }

func valueType[T any, P gridObject[T]]() wireType[T] {
	return wireType[T]{
		decode: func(raw any) T { return *decodeObject[T, P](asMap(raw)) },
		encode: func(obj T) any { return encodeObject(P(&obj)) },
	}
}
