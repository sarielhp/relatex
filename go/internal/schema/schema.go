// Package schema is the Go port of Relatex::Schema: the deliberately small JSON Schema
// vocabulary of relatex's contracts (schemas/*.json). An unsupported keyword fails; this is
// not a general JSON Schema engine. Failures name the JSON path of the offending value, with
// the Ruby reference's messages.
package schema

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/rubynum"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// ContractError reports a failure to load a consumer contract.
// Callers may degrade rejected evidence, but must return a contract load error.
type ContractError struct{ Err error }

func (e ContractError) Error() string { return e.Err.Error() }
func (e ContractError) Unwrap() error { return e.Err }

// Recover returns a contract load error or a stage refusal from a legacy validator.
func Recover(err *error) {
	recovered := recover()
	if failure, ok := recovered.(ContractError); ok {
		*err = failure
		return
	}
	stagefail.Handle(recovered, err)
}

var keywords = map[string]bool{
	"$schema": true, "title": true, "description": true, "type": true, "const": true, "enum": true,
	"minimum": true, "maximum": true, "required": true, "properties": true, "additionalProperties": true,
	"items": true, "oneOf": true, "pattern": true,
}

// The only admitted patterns: a full SHA-256 and an sRGB color.
var patterns = map[string]*regexp.Regexp{
	"^[0-9a-f]{64}$": regexp.MustCompile(`\A[0-9a-f]{64}\z`),
	"^#[0-9a-f]{6}$": regexp.MustCompile(`\A#[0-9a-f]{6}\z`),
	// A BCP 47 language tag (decision 080).
	"^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*$": regexp.MustCompile(`\A[a-z]{2,3}(?:-[A-Za-z0-9]{2,8})*\z`),
	// A computed CSS colour (a table's paint, paintmodel.TableColor).
	`^rgb\([0-9]{1,3}, [0-9]{1,3}, [0-9]{1,3}\)$`: regexp.MustCompile(`\Argb\([0-9]{1,3}, [0-9]{1,3}, [0-9]{1,3}\)\z`),
}

// Validate checks a value against a schema; it fails (stagefail.Fail) like Schema.validate!.
func Validate(value any, schema map[string]any, path string) {
	for key := range schema {
		if !keywords[key] {
			stagefail.Fail("Unsupported schema vocabulary at %s", path)
		}
	}
	if kind, ok := schema["type"]; ok && kind != nil && !hasType(value, asString(kind)) {
		stagefail.Fail("Schema type mismatch at %s", path)
	}
	if constant, ok := schema["const"]; ok && !canonjson.Equal(value, constant) {
		stagefail.Fail("Schema constant mismatch at %s", path)
	}
	if enum, ok := schema["enum"]; ok && enum != nil && !included(asList(enum), value) {
		stagefail.Fail("Schema enum mismatch at %s", path)
	}
	validatePattern(value, schema, path)
	validateRange(value, schema, path)
	if object, ok := value.(map[string]any); ok {
		validateObject(object, schema, path)
	}
	validateItems(value, schema, path)
	validateAlternatives(value, schema, path)
}

// validateItems recurses into a list's items.
func validateItems(value any, schema map[string]any, path string) {
	items, ok := schema["items"]
	if !ok {
		return
	}
	list, isList := value.([]any)
	if !isList {
		return
	}
	for index, item := range list {
		Validate(item, asMap(items), fmt.Sprintf("%s[%d]", path, index))
	}
}

// validateAlternatives requires exactly one of a schema's oneOf alternatives to hold.
func validateAlternatives(value any, schema map[string]any, path string) {
	alternatives, ok := schema["oneOf"]
	if !ok || alternatives == nil {
		return
	}
	matches := 0
	for _, alternative := range candidates(value, asList(alternatives)) {
		if Valid(value, asMap(alternative), path) {
			matches++
		}
	}
	if matches != 1 {
		stagefail.Fail("Schema alternative mismatch at %s (%d alternatives match)", path, matches)
	}
}

// Check validates a value and returns the contract's refusal.
func Check(value any, contract map[string]any, path string) (err error) {
	defer stagefail.Recover(&err)
	Validate(value, contract, path)
	return nil
}

// Valid reports whether a value validates.
func Valid(value any, schema map[string]any, path string) (valid bool) {
	defer func() {
		if recovered := recover(); recovered != nil {
			if _, ok := recovered.(stagefail.Failure); !ok {
				panic(recovered)
			}
			valid = false
		}
	}()
	Validate(value, schema, path)
	return true
}

func hasType(value any, kind string) bool {
	switch kind {
	case "object":
		_, ok := value.(map[string]any)
		return ok
	case "array":
		_, ok := value.([]any)
		return ok
	case "string":
		_, ok := value.(string)
		return ok
	case "integer":
		_, isInt := value.(int64)
		_, isBig := value.(canonjson.Integer)
		return isInt || isBig
	case "boolean":
		_, ok := value.(bool)
		return ok
	}
	stagefail.Fail("key not found: %q", kind) // Ruby's TYPES.fetch
	return false
}

func included(list []any, value any) bool {
	for _, item := range list {
		if canonjson.Equal(item, value) {
			return true
		}
	}
	return false
}

func validatePattern(value any, schema map[string]any, path string) {
	source, ok := schema["pattern"]
	if !ok {
		return
	}
	pattern, known := patterns[asString(source)]
	if !known {
		stagefail.Fail("Unsupported schema pattern at %s", path)
	}
	text, isString := value.(string)
	if !isString || !pattern.MatchString(text) {
		stagefail.Fail("Schema pattern mismatch at %s", path)
	}
}

func validateRange(value any, schema map[string]any, path string) {
	if minimum, ok := schema["minimum"]; ok && compare(value, minimum, path) < 0 {
		stagefail.Fail("Schema lower bound at %s", path)
	}
	if maximum, ok := schema["maximum"]; ok && compare(value, maximum, path) > 0 {
		stagefail.Fail("Schema upper bound at %s", path)
	}
}

// compare orders two numbers; Ruby raises comparing a number with anything else.
func compare(left, right any, path string) int {
	a, okLeft := rubynum.Number(left)
	b, okRight := rubynum.Number(right)
	if _, big := left.(canonjson.Integer); big || !okLeft || !okRight {
		stagefail.Fail("comparison of %T with %T failed at %s", left, right, path)
	}
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

func validateObject(value map[string]any, schema map[string]any, path string) {
	required := []any{}
	if list, ok := schema["required"]; ok {
		required = asList(list)
	}
	properties := map[string]any{}
	if declared, ok := schema["properties"]; ok {
		properties = asMap(declared)
	}
	missing := []string{}
	for _, key := range required {
		if _, ok := value[asString(key)]; !ok {
			missing = append(missing, asString(key))
		}
	}
	if len(missing) > 0 {
		stagefail.Fail("Schema missing field at %s: %s", path, joined(missing))
	}
	if additional, ok := schema["additionalProperties"]; ok && additional == false {
		unknown := []string{}
		for key := range value {
			if _, declared := properties[key]; !declared {
				unknown = append(unknown, key)
			}
		}
		if len(unknown) > 0 {
			stagefail.Fail("Schema unknown field at %s: %s", path, joined(unknown))
		}
	}
	keys := make([]string, 0, len(properties))
	for key := range properties {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if item, ok := value[key]; ok {
			Validate(item, asMap(properties[key]), path+"."+key)
		}
	}
}

func joined(names []string) string {
	return strings.Join(names, ", ")
}

// candidates is Schema.candidates: when every alternative requires one property to equal a
// constant (an event's kind), only the alternatives whose constant the value has can match.
func candidates(value any, alternatives []any) []any {
	key := discriminatorOf(alternatives)
	object, ok := value.(map[string]any)
	if key == "" || !ok {
		return alternatives
	}
	selected := []any{}
	for _, alternative := range alternatives {
		properties, _ := asMap(alternative)["properties"].(map[string]any)
		contract, _ := properties[key].(map[string]any)
		if canonjson.Equal(contract["const"], object[key]) {
			selected = append(selected, alternative)
		}
	}
	return selected
}

// discriminators are the answers of discriminator by the list they are for: each record of a paper asks. A schema does not change once it
// is used, and the key keeps the list, so that no other can stand at its address.
var discriminators sync.Map

type listIdentity struct {
	first *any
	count int
}

func discriminatorOf(alternatives []any) string {
	if len(alternatives) == 0 {
		return ""
	}
	list := listIdentity{&alternatives[0], len(alternatives)}
	if known, ok := discriminators.Load(list); ok {
		return asString(known)
	}
	found := discriminator(alternatives)
	discriminators.Store(list, found)
	return found
}

func discriminator(alternatives []any) string {
	var shared map[string]bool
	for _, alternative := range alternatives {
		object := asMap(alternative)
		properties, _ := object["properties"].(map[string]any)
		required, _ := object["required"].([]any)
		keys := map[string]bool{}
		for _, name := range required {
			contract, ok := properties[asString(name)].(map[string]any)
			if _, constant := contract["const"]; ok && constant {
				keys[asString(name)] = true
			}
		}
		shared = intersect(shared, keys)
	}
	names := make([]string, 0, len(shared))
	for name := range shared {
		names = append(names, name)
	}
	sort.Strings(names)
	if len(names) == 0 {
		return ""
	}
	return names[0]
}

func asMap(value any) map[string]any {
	m, ok := value.(map[string]any)
	if !ok {
		stagefail.Fail("expected an object, got %T", value)
	}
	return m
}

func asList(value any) []any {
	list, ok := value.([]any)
	if !ok {
		stagefail.Fail("expected an array, got %T", value)
	}
	return list
}

func asString(value any) string {
	text, ok := value.(string)
	if !ok {
		stagefail.Fail("expected a string, got %T", value)
	}
	return text
}

func intersect(shared, keys map[string]bool) map[string]bool {
	if shared == nil {
		return keys
	}
	result := map[string]bool{}
	for key := range shared {
		if keys[key] {
			result[key] = true
		}
	}
	return result
}
