package omap

import (
	"reflect"
	"testing"
)

func TestSetKeepsFirstInsertionOrder(t *testing.T) {
	m := New[string, int]()
	for index, key := range []string{"c", "a", "b"} {
		m.Set(key, index)
	}
	if got := m.Keys(); !reflect.DeepEqual(got, []string{"c", "a", "b"}) {
		t.Fatalf("Keys() = %v, want insertion order", got)
	}
	if got := m.Len(); got != 3 {
		t.Fatalf("Len() = %d, want 3", got)
	}
	if value, ok := m.Get("a"); !ok || value != 1 {
		t.Fatalf("Get(a) = %d, %t", value, ok)
	}
	if !m.Has("b") {
		t.Fatal("Has(b) = false")
	}
	if _, ok := m.Get("z"); ok {
		t.Fatal("Get(z) reported a value")
	}
	if m.Has("z") {
		t.Fatal("Has(z) = true")
	}
}

func TestSetExistingKeyKeepsItsPlaceAndUpdates(t *testing.T) {
	m := New[string, int]()
	m.Set("a", 1)
	m.Set("b", 2)
	m.Set("a", 3)
	if got := m.Keys(); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Fatalf("Keys() = %v, want the first positions", got)
	}
	if value, ok := m.Get("a"); !ok || value != 3 {
		t.Fatalf("Get(a) = %d, %t, want the update", value, ok)
	}
	if got := m.Len(); got != 2 {
		t.Fatalf("Len() = %d, want 2", got)
	}
}

func TestDeleteKeepsTheOrderOfTheRest(t *testing.T) {
	positions := []struct {
		name string
		key  string
		want []string
	}{
		{name: "first", key: "a", want: []string{"b", "c"}},
		{name: "middle", key: "b", want: []string{"a", "c"}},
		{name: "last", key: "c", want: []string{"a", "b"}},
	}
	for _, tc := range positions {
		t.Run(tc.name, func(t *testing.T) {
			m := New[string, int]()
			m.Set("a", 1)
			m.Set("b", 2)
			m.Set("c", 3)
			m.Delete(tc.key)
			if got := m.Keys(); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("Keys() = %v, want %v", got, tc.want)
			}
			if m.Has(tc.key) {
				t.Fatalf("deleted key %q is still present", tc.key)
			}
			if got := m.Len(); got != 2 {
				t.Fatalf("Len() = %d, want 2", got)
			}
		})
	}
}

func TestDeleteMissingKeyIsANoOp(t *testing.T) {
	m := New[string, int]()
	m.Set("a", 1)
	m.Delete("z")
	if got := m.Keys(); !reflect.DeepEqual(got, []string{"a"}) {
		t.Fatalf("Keys() = %v after deleting a missing key", got)
	}
	if got := m.Len(); got != 1 {
		t.Fatalf("Len() = %d, want 1", got)
	}
	m.Delete("a")
	if got := m.Len(); got != 0 {
		t.Fatalf("Len() = %d after deleting the only key", got)
	}
	if got := m.Keys(); len(got) != 0 {
		t.Fatalf("Keys() = %v, want none", got)
	}
	m.Set("b", 2)
	if key, value, ok := m.First(); !ok || key != "b" || value != 2 {
		t.Fatalf("First() = %q, %d, %t after reuse", key, value, ok)
	}
}

func TestFirst(t *testing.T) {
	m := New[int, string]()
	if key, value, ok := m.First(); ok || key != 0 || value != "" {
		t.Fatalf("First() on an empty map = %d, %q, %t", key, value, ok)
	}
	m.Set(7, "seven")
	m.Set(8, "eight")
	if key, value, ok := m.First(); !ok || key != 7 || value != "seven" {
		t.Fatalf("First() = %d, %q, %t", key, value, ok)
	}
	m.Delete(7)
	if key, value, ok := m.First(); !ok || key != 8 || value != "eight" {
		t.Fatalf("First() after deleting the first = %d, %q, %t", key, value, ok)
	}
}

func TestEachVisitsEveryPairInOrder(t *testing.T) {
	m := New[string, int]()
	m.Set("b", 2)
	m.Set("a", 1)
	m.Set("c", 3)
	var keys []string
	var values []int
	m.Each(func(key string, value int) {
		keys = append(keys, key)
		values = append(values, value)
	})
	if !reflect.DeepEqual(keys, []string{"b", "a", "c"}) {
		t.Fatalf("Each keys = %v", keys)
	}
	if !reflect.DeepEqual(values, []int{2, 1, 3}) {
		t.Fatalf("Each values = %v", values)
	}
	New[string, int]().Each(func(string, int) {
		t.Fatal("Each visited a pair of an empty map")
	})
}

func TestKeysIsACopy(t *testing.T) {
	m := New[string, int]()
	m.Set("a", 1)
	keys := m.Keys()
	keys[0] = "changed"
	if got := m.Keys(); !reflect.DeepEqual(got, []string{"a"}) {
		t.Fatalf("Keys() shares its slice: %v", got)
	}
}
