package schema

import (
	"errors"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// failure runs fn and returns the stage failure it raised, if any.
func failure(t *testing.T, fn func()) (raised stagefail.Failure) {
	t.Helper()
	defer func() {
		recovered := recover()
		if recovered == nil {
			return
		}
		var ok bool
		raised, ok = recovered.(stagefail.Failure)
		if !ok {
			t.Fatalf("panic %T, want stagefail.Failure", recovered)
		}
	}()
	fn()
	return raised
}

// expectRefusal asserts that a value is refused with exactly want.
func expectRefusal(t *testing.T, value any, contract map[string]any, path, want string) {
	t.Helper()
	if msg := failure(t, func() { Validate(value, contract, path) }).Message; msg != want {
		t.Errorf("Validate(%#v, %s) message = %q, want %q", value, path, msg, want)
	}
}

func TestValidateAcceptsMatchingValue(t *testing.T) {
	contract := map[string]any{
		"type":     "object",
		"required": []any{"name"},
		"properties": map[string]any{
			"name":  map[string]any{"type": "string", "pattern": "^[0-9a-f]{64}$"},
			"count": map[string]any{"type": "integer", "minimum": int64(1), "maximum": int64(3)},
			"tags":  map[string]any{"items": map[string]any{"type": "string"}},
		},
	}
	value := map[string]any{
		"name":  "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		"count": int64(2),
		"tags":  []any{"a", "b"},
	}
	if err := Check(value, contract, "$"); err != nil {
		t.Fatalf("Check = %v, want nil", err)
	}
	if !Valid(value, contract, "$") {
		t.Fatal("Valid = false, want true")
	}
}

func TestValidateTypeMismatch(t *testing.T) {
	expectRefusal(t, int64(1), map[string]any{"type": "string"}, "$.x", "Schema type mismatch at $.x")
	if Valid(int64(1), map[string]any{"type": "string"}, "$.x") {
		t.Fatal("Valid = true, want false")
	}
	if err := Check(int64(1), map[string]any{"type": "string"}, "$.x"); err == nil {
		t.Fatal("Check = nil, want the refusal")
	}
}

func TestValidateConstAndEnum(t *testing.T) {
	enum := map[string]any{"enum": []any{"a", int64(2), nil}}
	for _, value := range []any{"a", int64(2), nil} {
		if !Valid(value, enum, "$") {
			t.Fatalf("%#v refused by enum", value)
		}
	}
	refusals := []struct {
		value    any
		contract map[string]any
		path     string
		message  string
	}{
		{"b", map[string]any{"const": "a"}, "$.kind", "Schema constant mismatch at $.kind"},
		{true, enum, "$.e", "Schema enum mismatch at $.e"},
	}
	for _, refusal := range refusals {
		if msg := failure(t, func() { Validate(refusal.value, refusal.contract, refusal.path) }).Message; msg != refusal.message {
			t.Errorf("message = %q, want %q", msg, refusal.message)
		}
	}
	// A null enum is no constraint, like the Ruby reference.
	if !Valid("anything", map[string]any{"enum": nil}, "$") {
		t.Fatal("null enum refused a value")
	}
}

func TestValidateVocabularyAndPattern(t *testing.T) {
	refusals := []struct {
		value    any
		contract map[string]any
		message  string
	}{
		{"x", map[string]any{"format": "date"}, "Unsupported schema vocabulary at $.d"},
		{"23373b", map[string]any{"pattern": "^#[0-9a-f]{6}$"}, "Schema pattern mismatch at $.color"},
		{"x", map[string]any{"pattern": "^x$"}, "Unsupported schema pattern at $.p"},
	}
	paths := []string{"$.d", "$.color", "$.p"}
	for index, refusal := range refusals {
		if msg := failure(t, func() { Validate(refusal.value, refusal.contract, paths[index]) }).Message; msg != refusal.message {
			t.Errorf("message = %q, want %q", msg, refusal.message)
		}
	}
	if !Valid("rgb(1, 2, 3)", map[string]any{"pattern": `^rgb\([0-9]{1,3}, [0-9]{1,3}, [0-9]{1,3}\)$`}, "$") {
		t.Fatal("computed colour refused")
	}
	if !Valid("en-GB", map[string]any{"pattern": "^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*$"}, "$") {
		t.Fatal("language tag refused")
	}
}

func TestValidateRange(t *testing.T) {
	limits := map[string]any{"minimum": int64(1), "maximum": int64(3)}
	for _, value := range []any{int64(1), int64(3), canonjson.Float(2.5)} {
		if !Valid(value, limits, "$") {
			t.Fatalf("%#v refused by range", value)
		}
	}
	big := canonjson.Integer("123456789012345678901234567890") // beyond int64
	refusals := []struct {
		value    any
		contract map[string]any
		message  string
	}{
		{int64(0), limits, "Schema lower bound at $.n"},
		{int64(4), limits, "Schema upper bound at $.n"},
		{"2", map[string]any{"minimum": int64(1)}, "comparison of string with int64 failed at $.n"},
		{int64(1), map[string]any{"maximum": big}, "comparison of int64 with canonjson.Integer failed at $.n"},
	}
	for _, refusal := range refusals {
		if msg := failure(t, func() { Validate(refusal.value, refusal.contract, "$.n") }).Message; msg != refusal.message {
			t.Errorf("message = %q, want %q", msg, refusal.message)
		}
	}
}

func TestValidateTypes(t *testing.T) {
	accepted := []struct {
		value any
		kind  string
	}{
		{int64(7), "integer"},
		{canonjson.Integer("12345678901234567890"), "integer"},
		{[]any{}, "array"},
		{true, "boolean"},
		{map[string]any{}, "object"},
		{"s", "string"},
	}
	for _, test := range accepted {
		if !Valid(test.value, map[string]any{"type": test.kind}, "$") {
			t.Errorf("%#v refused as %s", test.value, test.kind)
		}
	}
	if msg := failure(t, func() {
		Validate("s", map[string]any{"type": "number"}, "$.t")
	}).Message; msg != `key not found: "number"` {
		t.Fatalf("unknown type message = %q", msg)
	}
	// A null type is no constraint.
	if !Valid(1, map[string]any{"type": nil}, "$") {
		t.Fatal("null type refused a value")
	}
}

func TestValidateObjectShape(t *testing.T) {
	contract := map[string]any{
		"type":                 "object",
		"required":             []any{"b", "a"},
		"additionalProperties": false,
		"properties": map[string]any{
			"a": map[string]any{"type": "string"},
			"b": map[string]any{"items": map[string]any{"type": "integer"}},
		},
	}
	if err := Check(map[string]any{"a": "x", "b": []any{int64(1)}}, contract, "$"); err != nil {
		t.Fatalf("Check = %v", err)
	}
	expectRefusal(t, map[string]any{"a": "x"}, contract, "$.doc", "Schema missing field at $.doc: b")
	expectRefusal(t, map[string]any{"a": "x", "b": []any{}, "z": true}, contract, "$.doc", "Schema unknown field at $.doc: z")
	expectRefusal(t, map[string]any{"a": "x", "b": []any{"two"}}, contract, "$.doc", "Schema type mismatch at $.doc.b[0]")
	// A wrong-typed value under an object contract fails before object validation.
	expectRefusal(t, "x", contract, "$", "Schema type mismatch at $")
}

func oneOfContract() map[string]any {
	alternative := func(kind, field string) map[string]any {
		return map[string]any{
			"type":     "object",
			"required": []any{"kind", field},
			"properties": map[string]any{
				"kind": map[string]any{"const": kind},
				field:  map[string]any{"type": "string"},
			},
		}
	}
	return map[string]any{"oneOf": []any{alternative("a", "alpha"), alternative("b", "beta")}}
}

func TestValidateOneOfDiscriminated(t *testing.T) {
	contract := oneOfContract()
	if !Valid(map[string]any{"kind": "a", "alpha": "x"}, contract, "$") {
		t.Fatal("matching alternative refused")
	}
	if !Valid(map[string]any{"kind": "b", "beta": "x"}, contract, "$") {
		t.Fatal("second alternative refused")
	}
	// Only the alternative named by the discriminator is tried, so a and b never both match.
	expectRefusal(t, map[string]any{"kind": "c", "alpha": "x"}, contract, "$.event", "Schema alternative mismatch at $.event (0 alternatives match)")
	// A non-object value is tried against every alternative.
	expectRefusal(t, []any{}, contract, "$.event", "Schema alternative mismatch at $.event (0 alternatives match)")
	// A null oneOf is no constraint.
	if !Valid("free", map[string]any{"oneOf": nil}, "$") {
		t.Fatal("null oneOf refused a value")
	}
}

func TestValidateOneOfWithoutDiscriminator(t *testing.T) {
	contract := map[string]any{"oneOf": []any{
		map[string]any{"type": "string"},
		map[string]any{"type": "string", "const": "x"},
	}}
	if !Valid("y", contract, "$") {
		t.Fatal("one matching alternative refused")
	}
	expectRefusal(t, "x", contract, "$.v", "Schema alternative mismatch at $.v (2 alternatives match)")
	// Alternatives without properties or required intersect to no discriminator.
	if !Valid("y", map[string]any{"oneOf": []any{map[string]any{}, map[string]any{"const": "x"}}}, "$") {
		t.Fatal("empty alternative refused")
	}
}

func TestContractErrorAndRecover(t *testing.T) {
	cause := errors.New("bad contract")
	contract := ContractError{Err: cause}
	if contract.Error() != "bad contract" || !errors.Is(contract, cause) {
		t.Fatalf("ContractError = %q, Is = %v", contract.Error(), errors.Is(contract, cause))
	}
	var err error
	func() {
		defer Recover(&err)
		panic(ContractError{Err: cause})
	}()
	if !errors.Is(err, cause) {
		t.Fatalf("Recover(ContractError) = %v", err)
	}
	err = nil
	func() {
		defer Recover(&err)
		stagefail.Fail("refused")
	}()
	if !errors.Is(err, (stagefail.Failure{Message: "refused"})) {
		t.Fatalf("Recover(Failure) = %#v", err)
	}
	// A panic that is neither a contract error nor a stage failure continues.
	bubbled := func() (recovered any) {
		defer func() { recovered = recover() }()
		defer Recover(&err)
		panic("boom")
	}()
	if bubbled != "boom" {
		t.Fatalf("Recover re-panicked %#v, want boom", bubbled)
	}
}

func TestMalformedSchema(t *testing.T) {
	cases := map[string]struct {
		value    any
		contract map[string]any
		message  string
	}{
		"items":      {[]any{int64(1)}, map[string]any{"items": "not an object"}, "expected an object, got string"},
		"enum":       {"a", map[string]any{"enum": "not an array"}, "expected an array, got string"},
		"required":   {map[string]any{}, map[string]any{"required": "kind"}, "expected an array, got string"},
		"properties": {map[string]any{}, map[string]any{"properties": "maps"}, "expected an object, got string"},
		"type":       {"a", map[string]any{"type": int64(1)}, "expected a string, got int64"},
		"pattern":    {"a", map[string]any{"pattern": true}, "expected a string, got bool"},
	}
	for name, test := range cases {
		if msg := failure(t, func() { Validate(test.value, test.contract, "$") }).Message; msg != test.message {
			t.Errorf("%s: message = %q, want %q", name, msg, test.message)
		}
		if Valid(test.value, test.contract, "$") {
			t.Errorf("%s: Valid = true", name)
		}
	}
}
