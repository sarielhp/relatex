package reportclone

import (
	"reflect"
	"testing"
)

type item struct {
	N    int
	List []int
}

type record struct {
	Pointer *item
	Array   [2]int
	Map     map[string]any
	Value   any
}

func TestCloneCopiesEveryContainer(t *testing.T) {
	source := record{
		Pointer: &item{N: 1, List: []int{1, 2}},
		Array:   [2]int{3, 4},
		Map:     map[string]any{"nested": map[string]any{"n": 5}, "list": []any{6}},
		Value:   []int{7},
	}
	clone := Clone(source, nil)
	if clone.Pointer == source.Pointer || clone.Map["nested"].(map[string]any)["n"] != 5 {
		t.Fatal("clone shares a container")
	}
	clone.Pointer.N, clone.Pointer.List[0] = 10, 11
	clone.Array[0] = 12
	clone.Map["nested"].(map[string]any)["n"] = 13
	clone.Map["list"].([]any)[0] = 14
	clone.Value.([]int)[0] = 15
	if source.Pointer.N != 1 || source.Pointer.List[0] != 1 || source.Array[0] != 3 ||
		source.Map["nested"].(map[string]any)["n"] != 5 || source.Map["list"].([]any)[0] != 6 ||
		source.Value.([]int)[0] != 7 {
		t.Fatalf("mutating the clone changed the source: %+v", source)
	}
}

func TestCloneKeepsNilAndSharesRetainedReferences(t *testing.T) {
	shared := map[string]int{"n": 1}
	source := map[string]any{"nil": nil, "nilSlice": []int(nil), "a": shared, "b": shared}
	clone := Clone(source, nil)
	if clone["nil"] != nil || !reflect.ValueOf(clone["nilSlice"]).IsNil() {
		t.Fatalf("nil containers = %#v", clone)
	}
	a, b := clone["a"].(map[string]int), clone["b"].(map[string]int)
	a["n"] = 2
	if b["n"] != 2 || shared["n"] != 1 {
		t.Errorf("shared source was not retained in the clone: a=%v b=%v source=%v", a, b, shared)
	}
}

func TestCloneSeparatesSliceViews(t *testing.T) {
	base := []int{1, 2, 3}
	clone := Clone(map[string]any{"short": base[:2], "long": base[:3]}, nil)
	clone["short"].([]int)[0] = 9
	clone["long"].([]int)[2] = 8
	if base[0] != 1 || base[2] != 3 {
		t.Fatalf("a slice view leaked into the source: %v", base)
	}
}

func TestClonePreservesCyclesWithinTheClone(t *testing.T) {
	cycle := map[string]any{}
	cycle["self"] = cycle
	clone := Clone(cycle, nil)
	if reflect.ValueOf(clone["self"]).Pointer() != reflect.ValueOf(clone).Pointer() {
		t.Error("the cycle does not point at the clone")
	}
	clone["self"].(map[string]any)["mark"] = true
	if cycle["mark"] != nil {
		t.Error("mutating the cloned cycle changed the source")
	}
}

func TestCloneProjectionOutcomes(t *testing.T) {
	source := map[string]any{"a": 1, "b": 2}
	clone := Clone(source, func(value any) (any, bool) {
		return nil, value == any(1)
	})
	if clone["a"] != nil || clone["b"] != 2 {
		t.Errorf("projection = %#v", clone)
	}
	plain := Clone(source, func(any) (any, bool) { return nil, false })
	plain["b"] = 3
	if source["b"] != 2 {
		t.Error("an unmatched projector broke the copy")
	}
}

func TestClonePointerToPointer(t *testing.T) {
	inner := &item{N: 1}
	source := &inner
	clone := Clone(source, nil)
	if *clone == inner {
		t.Fatal("pointer clone shares the pointee")
	}
	(*clone).N = 2
	if inner.N != 1 {
		t.Error("mutating the cloned pointee changed the source")
	}
}
