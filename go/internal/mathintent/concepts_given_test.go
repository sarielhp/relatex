package mathintent

import "testing"

func TestGivenAndInnerProductCoreVocabulary(t *testing.T) {
	vocab := Vocabulary()
	if len(vocab) != 16 {
		t.Fatalf("len(Vocabulary()) = %d, want 16", len(vocab))
	}
	if vocab[14].Name != Given || vocab[15].Name != InnerProduct {
		t.Fatalf("Vocabulary()[14:16] = %q, %q; want %q, %q", vocab[14].Name, vocab[15].Name, Given, InnerProduct)
	}

	for _, name := range []Concept{Given, InnerProduct} {
		spec, ok := Lookup(name)
		if !ok {
			t.Fatalf("Lookup(%q) not found", name)
		}
		if len(spec.Fixities) != 2 || spec.Fixities[0] != "" || spec.Fixities[1] != ":infix" {
			t.Fatalf("Lookup(%q).Fixities = %q, want [\"\" \":infix\"]", name, spec.Fixities)
		}
	}

	got, err := Build(Given, []string{"a", "b"})
	if err != nil {
		t.Fatalf("Build(Given, [a b]) error: %v", err)
	}
	if got != "given($a,$b)" {
		t.Errorf("Build(Given, [a b]) = %q, want %q", got, "given($a,$b)")
	}

	got, err = Build(InnerProduct, []string{"u", "v"})
	if err != nil {
		t.Fatalf("Build(InnerProduct, [u v]) error: %v", err)
	}
	if got != "inner-product($u,$v)" {
		t.Errorf("Build(InnerProduct, [u v]) = %q, want %q", got, "inner-product($u,$v)")
	}

	if _, err := Build(Given, []string{"a"}); err == nil {
		t.Error("Build(Given, [a]) succeeded, want error")
	}

	cases := []struct {
		input   string
		wantErr bool
	}{
		{"given:infix($a,$b)", false},
		{"inner-product($u,$v)", false},
		{"inner-product:infix($u,$v)", false},
		{"given($a)", true},
		{"inner-product($u,$v,$w)", true},
		{"given:postfix($a,$b)", true},
	}
	for _, tc := range cases {
		err := Validate(tc.input)
		if (err != nil) != tc.wantErr {
			t.Errorf("Validate(%q) error = %v, wantErr %v", tc.input, err, tc.wantErr)
		}
	}
}
