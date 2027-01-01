package mathintent

import "testing"

func TestExtendedVocabulary(t *testing.T) {
	ext := Extended()
	if len(ext) != 11 {
		t.Fatalf("len(Extended()) = %d, want 11", len(ext))
	}
	if got := len(Vocabulary()); got != 16 {
		t.Fatalf("len(Vocabulary()) = %d, want 16", got)
	}

	for _, spec := range ext {
		got, ok := Lookup(spec.Name)
		if !ok {
			t.Errorf("Lookup(%q) not found", spec.Name)
			continue
		}
		if got.Min != spec.Min || got.Max != spec.Max {
			t.Errorf("Lookup(%q) Min/Max = %d/%d, want %d/%d", spec.Name, got.Min, got.Max, spec.Min, spec.Max)
		}
	}

	first := Extended()
	if len(first) == 0 || len(first[0].Fixities) == 0 {
		t.Fatal("Extended() first entry has no fixities")
	}
	original := first[0].Fixities[0]
	first[0].Fixities[0] = "mutated"
	second := Extended()
	if second[0].Fixities[0] != original {
		t.Errorf("Extended() shares storage: got %q, want %q", second[0].Fixities[0], original)
	}
}

func TestExtendedBuildAndValidate(t *testing.T) {
	built := []struct {
		name Concept
		args []string
		want string
	}{
		{HermitianTranspose, []string{"a"}, "hermitian-transpose($a)"},
		{Expectation, []string{"a", "b"}, "expectation($a,$b)"},
		{NamedSymbol, nil, "name"},
		{Restriction, []string{"f", "s"}, "restriction($f,$s)"},
	}

	for _, tc := range built {
		got, err := Build(tc.name, tc.args)
		if err != nil {
			t.Errorf("Build(%q, %v) error: %v", tc.name, tc.args, err)
			continue
		}
		if got != tc.want {
			t.Errorf("Build(%q, %v) = %q, want %q", tc.name, tc.args, got, tc.want)
		}
		if err := Validate(got); err != nil {
			t.Errorf("Validate(%q) error: %v", got, err)
		}
	}

	invalidArity := []struct {
		name Concept
		args []string
	}{
		{Satisfies, []string{"a"}},
		{Closure, []string{"a", "b"}},
	}
	for _, tc := range invalidArity {
		if got, err := Build(tc.name, tc.args); err == nil {
			t.Errorf("Build(%q, %v) = %q, want error", tc.name, tc.args, got)
		}
	}

	for _, intent := range []string{"closure($a,$b)", "hermitian-transpose:infix($a)"} {
		if err := Validate(intent); err == nil {
			t.Errorf("Validate(%q) = nil, want error", intent)
		}
	}
}

func TestAlwaysConfirm(t *testing.T) {
	tests := []struct {
		name Concept
		want bool
	}{
		{Transpose, true},
		{HermitianTranspose, true},
		{Adjoint, true},
		{Norm, false},
		{Expectation, false},
		{Inverse, false},
		{Closure, false},
		{Concept("unknown"), false},
	}

	for _, tc := range tests {
		if got := AlwaysConfirm(tc.name); got != tc.want {
			t.Errorf("AlwaysConfirm(%q) = %v, want %v", tc.name, got, tc.want)
		}
	}
}
