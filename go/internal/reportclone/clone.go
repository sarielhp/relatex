// Package reportclone copies open JSON fields for browser and accessibility reports.
package reportclone

import "reflect"

// Clone copies a JSON value, retaining its container and numeric types. A projection can replace
// application-specific values stored in interface fields before they are copied.
func Clone[T any](value T, project func(any) (any, bool)) T {
	var owned T
	src := reflect.ValueOf(&value).Elem()
	reflect.ValueOf(&owned).Elem().Set(copyValue(src, make(map[reference]reflect.Value), project))
	return owned
}

// A caller may share a container or point it back at itself. Slice views sharing a first
// element can have different lengths.
type reference struct {
	typ     reflect.Type
	address uintptr
	length  int
}

func copyValue(value reflect.Value, seen map[reference]reflect.Value, project func(any) (any, bool)) reflect.Value {
	switch value.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Slice:
		if value.IsNil() {
			return value
		}
		return copyReference(value, seen, project)
	case reflect.Interface:
		if value.IsNil() {
			return value
		}
		out := reflect.New(value.Type()).Elem()
		if project != nil {
			if projected, ok := project(value.Interface()); ok {
				if projected != nil {
					// The projector may borrow a container from the input. Clone its
					// contents as returned, independently of the source traversal.
					out.Set(copyValue(reflect.ValueOf(projected), make(map[reference]reflect.Value), nil))
				}
				return out
			}
		}
		out.Set(copyValue(value.Elem(), seen, project))
		return out
	case reflect.Array:
		out := reflect.New(value.Type()).Elem()
		for i := 0; i < value.Len(); i++ {
			out.Index(i).Set(copyValue(value.Index(i), seen, project))
		}
		return out
	case reflect.Struct:
		out := reflect.New(value.Type()).Elem()
		out.Set(value)
		for i := 0; i < value.NumField(); i++ {
			if out.Field(i).CanSet() {
				out.Field(i).Set(copyValue(value.Field(i), seen, project))
			}
		}
		return out
	default:
		return value
	}
}

func copyReference(value reflect.Value, seen map[reference]reflect.Value, project func(any) (any, bool)) reflect.Value {
	key := reference{typ: value.Type(), address: value.Pointer()}
	if value.Kind() == reflect.Slice {
		key.length = value.Len()
	}
	if out, found := seen[key]; found {
		return out
	}
	switch value.Kind() {
	case reflect.Map:
		out := reflect.MakeMapWithSize(value.Type(), value.Len())
		seen[key] = out
		entries := value.MapRange()
		for entries.Next() {
			out.SetMapIndex(entries.Key(), copyValue(entries.Value(), seen, project))
		}
		return out
	case reflect.Slice:
		out := reflect.MakeSlice(value.Type(), value.Len(), value.Len())
		seen[key] = out
		for i := 0; i < value.Len(); i++ {
			out.Index(i).Set(copyValue(value.Index(i), seen, project))
		}
		return out
	default:
		out := reflect.New(value.Type().Elem()).Convert(value.Type())
		seen[key] = out
		out.Elem().Set(copyValue(value.Elem(), seen, project))
		return out
	}
}
