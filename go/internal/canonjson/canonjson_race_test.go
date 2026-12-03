package canonjson

import (
	"math"
	"strings"
	"sync"
	"testing"
)

func TestConcurrentDecodeEncodeEqual(t *testing.T) {
	document := `{"b":[1,2,{"c":true}],"a":"x\u00e9","f":1.5,"big":123456789012345678901234567890}`
	value, err := Decode(strings.NewReader(document))
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var wait sync.WaitGroup
	for range 8 {
		wait.Go(func() {
			for range 50 {
				decoded, err := Decode(strings.NewReader(document))
				if err != nil || !Equal(decoded, value) {
					t.Errorf("Decode = %v, %v", decoded, err)
					return
				}
				if again, err := Marshal(decoded); err != nil || string(again) != string(encoded) {
					t.Errorf("Marshal = %q, %v", again, err)
					return
				}
			}
		})
	}
	wait.Wait()
}

func TestDecodeAdversarialInputs(t *testing.T) {
	for _, input := range []string{
		`{"a":[1,2`, `"unterminated`, strings.Repeat("[", 20000) + strings.Repeat("]", 20000),
		`NaN`, `Infinity`, `{"a":1} {"b":2}`, `01`, `[,]`,
	} {
		if _, err := Decode(strings.NewReader(input)); err == nil {
			t.Errorf("Decode(%.40q) succeeded, want an error", input)
		}
	}
	value, err := Decode(strings.NewReader(`"\ud800"`))
	if text, ok := value.(string); err != nil || !ok || !strings.ContainsRune(text, '\uFFFD') {
		t.Fatalf("surrogate decode = %#v, %v; want U+FFFD", value, err)
	}
	value, err = Decode(strings.NewReader(`123456789012345678901234567890`))
	if big, ok := value.(Integer); err != nil || !ok || string(big) != "123456789012345678901234567890" {
		t.Fatalf("huge integer = %#v, %v", value, err)
	}
	if _, err := Marshal(Float(math.NaN())); err == nil {
		t.Error("Marshal(NaN) succeeded")
	}
}
