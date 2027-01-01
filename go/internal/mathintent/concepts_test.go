package mathintent

import "testing"

func TestVocabulary(t *testing.T) {
	want := []Concept{
		Transpose,
		Inverse,
		ConditionalProbability,
		Probability,
		Norm,
		AbsoluteValue,
		Cardinality,
		Power,
		SuchThat,
		Divides,
		ComposedWith,
		ComplexConjugate,
		Derivative,
		PartialDerivative,
		Given,
		InnerProduct,
	}
	vocab := Vocabulary()
	if len(vocab) != len(want) {
		t.Fatalf("Vocabulary() has %d entries, want %d", len(vocab), len(want))
	}
	seen := map[Concept]bool{}
	for i, name := range want {
		if vocab[i].Name != name {
			t.Errorf("entry %d is %q, want %q", i, vocab[i].Name, name)
		}
		if seen[vocab[i].Name] {
			t.Errorf("duplicate concept %q", vocab[i].Name)
		}
		seen[vocab[i].Name] = true
		if vocab[i].Fallback == "" {
			t.Errorf("entry %q has empty Fallback", vocab[i].Name)
		}
	}
	vocab[0].Name = "changed"
	vocab[0].Fallback = "changed"
	vocab[0].Fixities[0] = "changed"
	again := Vocabulary()
	if again[0].Name != Transpose || again[0].Fallback == "changed" || again[0].Fixities[0] != "" {
		t.Errorf("Vocabulary() result shares storage with table: %+v", again[0])
	}
}

func TestLookup(t *testing.T) {
	spec, ok := Lookup(Power)
	if !ok || spec.Name != Power {
		t.Fatalf("Lookup(Power) = %+v, %v; want Power, true", spec, ok)
	}
	if _, ok := Lookup(Concept("not-a-concept")); ok {
		t.Fatal("Lookup of unknown concept succeeded")
	}
}

func TestBuild(t *testing.T) {
	tests := []struct {
		name    Concept
		args    []string
		want    string
		wantErr bool
	}{
		{Transpose, []string{"a"}, "transpose($a)", false},
		{Power, []string{"b", "e"}, "power($b,$e)", false},
		{Probability, nil, "probability", false},
		{PartialDerivative, []string{"f", "x", "2"}, "", true},
		{Concept("not-a-concept"), []string{"a"}, "", true},
		{ConditionalProbability, []string{"a"}, "", true},
		{Transpose, []string{"a", "b"}, "", true},
		{Transpose, []string{"$a"}, "", true},
		{Transpose, []string{"a b"}, "", true},
	}
	for _, tc := range tests {
		got, err := Build(tc.name, tc.args)
		if (err != nil) != tc.wantErr {
			t.Errorf("Build(%q, %v) error = %v, wantErr %v", tc.name, tc.args, err, tc.wantErr)
			continue
		}
		if !tc.wantErr && got != tc.want {
			t.Errorf("Build(%q, %v) = %q, want %q", tc.name, tc.args, got, tc.want)
		}
	}
}

func TestBuildAllMinMax(t *testing.T) {
	alphabet := "abcdefghijklmnopqrstuvwxyz"
	for _, spec := range Vocabulary() {
		args := make([]string, spec.Min)
		for i := range args {
			args[i] = string(alphabet[i])
		}
		if _, err := Build(spec.Name, args); err != nil {
			t.Errorf("Build(%q, min args %v) = %v", spec.Name, args, err)
		}
		if spec.Max >= 0 {
			args = make([]string, spec.Max)
			for i := range args {
				args[i] = string(alphabet[i])
			}
			if _, err := Build(spec.Name, args); err != nil {
				t.Errorf("Build(%q, max args %v) = %v", spec.Name, args, err)
			}
		}
	}
}
