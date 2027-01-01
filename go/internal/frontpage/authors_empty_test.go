package frontpage

import "testing"

func TestValidateAuthorsTypedAcceptsNone(t *testing.T) {
	if err := ValidateAuthorsTyped(nil); err != nil {
		t.Fatalf("ValidateAuthorsTyped(nil) = %v, want nil", err)
	}
	if err := ValidateAuthorsTyped([]Author{}); err != nil {
		t.Fatalf("ValidateAuthorsTyped([]Author{}) = %v, want nil", err)
	}
	if err := ValidateAuthorsTyped([]Author{{Name: ""}}); err == nil {
		t.Fatal("ValidateAuthorsTyped accepted an author with a blank name")
	}
}
