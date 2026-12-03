package legacyinput

import (
	"testing"

	"github.com/sarielhp/relatex/internal/stagefail"
)

// shimReport is a probe report that built with the inputenc compatibility shim.
func shimReport(entries ...any) map[string]any {
	return map[string]any{
		"compatibility":    []any{map[string]any{"shim": "inputenc"}},
		"reencoded_inputs": entries,
	}
}

func mustPanic(t *testing.T, want string, fn func()) {
	t.Helper()
	defer func() {
		recovered := recover()
		failure, ok := recovered.(stagefail.Failure)
		if !ok || failure.Message != want {
			t.Fatalf("panicked with %#v, want failure %q", recovered, want)
		}
	}()
	fn()
}

func TestKnownAcceptsInputencTablesAndRejectsOthers(t *testing.T) {
	for _, encoding := range []string{"latin1", "latin9", "cp1252", "ansinew"} {
		if !Known(encoding) {
			t.Errorf("Known(%q) = false", encoding)
		}
	}
	for _, encoding := range []string{"", "latin2", "utf8", "LATIN1"} {
		if Known(encoding) {
			t.Errorf("Known(%q) = true", encoding)
		}
	}
}

func TestRecordsIndexesEntriesByPath(t *testing.T) {
	main := map[string]any{"path": "main.tex", "encoding": "latin1"}
	chapter := map[string]any{"path": "chapters/one.tex", "encoding": "latin9"}
	records := Records(shimReport(main, chapter))
	if len(records) != 2 {
		t.Fatalf("records = %#v", records)
	}
	if records["main.tex"]["encoding"] != "latin1" {
		t.Errorf("main.tex = %#v", records["main.tex"])
	}
	if records["chapters/one.tex"]["encoding"] != "latin9" {
		t.Errorf("chapters/one.tex = %#v", records["chapters/one.tex"])
	}
}

func TestRecordsReturnsEmptyMapWithoutEntries(t *testing.T) {
	for _, report := range []map[string]any{
		{},
		{"reencoded_inputs": nil},
		{"reencoded_inputs": "not a list"},
	} {
		if records := Records(report); len(records) != 0 {
			t.Errorf("Records(%v) = %#v", report, records)
		}
	}
}

func TestRecordsRefusesANonObjectEntry(t *testing.T) {
	mustPanic(t, "expected an object, got string", func() {
		Records(map[string]any{"reencoded_inputs": []any{"bad"}})
	})
}

func TestAsTextReadsNilStringsAndOtherValues(t *testing.T) {
	cases := []struct {
		value any
		want  string
	}{
		{nil, ""},
		{"main.tex", "main.tex"},
		{"", ""},
		{42, "42"},
		{true, "true"},
	}
	for _, item := range cases {
		if got := asText(item.value); got != item.want {
			t.Errorf("asText(%#v) = %q, want %q", item.value, got, item.want)
		}
	}
}

func TestApplyReturnsTheRecordedReencoding(t *testing.T) {
	original := []byte{'c', 'a', 'f', 0xE9}
	text := []byte("café")
	entry := map[string]any{
		"encoding":         "latin1",
		"sha256":           Digest(original),
		"reencoded_sha256": Digest(text),
	}
	got := Apply(original, entry, shimReport())
	if string(got) != string(text) {
		t.Fatalf("Apply = %q, want %q", got, text)
	}
}

func TestApplyRefusesMissingShimOrDigests(t *testing.T) {
	original := []byte{'c', 'a', 'f', 0xE9}
	text := []byte("café")
	entry := map[string]any{
		"encoding":         "latin1",
		"sha256":           Digest(original),
		"reencoded_sha256": Digest(text),
	}
	withoutShim := map[string]any{
		"compatibility":    []any{map[string]any{"shim": "other"}},
		"reencoded_inputs": []any{entry},
	}
	mustPanic(t, "Re-encoded input record mismatch", func() {
		Apply(original, entry, withoutShim)
	})
	wrongResult := map[string]any{
		"encoding":         "latin1",
		"sha256":           Digest(original),
		"reencoded_sha256": Digest([]byte("other")),
	}
	mustPanic(t, "Re-encoded input record mismatch", func() {
		Apply(original, wrongResult, shimReport())
	})
	unknown := map[string]any{
		"encoding":         "latin2",
		"sha256":           Digest(original),
		"reencoded_sha256": Digest(text),
	}
	mustPanic(t, "Re-encoded input record mismatch", func() {
		Apply(original, unknown, shimReport())
	})
}

func TestVerifyReencodingChecksShimEncodingAndDigests(t *testing.T) {
	original := []byte{'c', 'a', 'f', 0xE9}
	text := []byte("café")
	got, err := VerifyReencoding(original, "latin1", Digest(original), Digest(text), true)
	if err != nil || string(got) != string(text) {
		t.Fatalf("VerifyReencoding = %q, %v", got, err)
	}
	cases := []struct {
		name      string
		encoding  string
		archive   string
		reencoded string
		hasShim   bool
	}{
		{"no shim", "latin1", Digest(original), Digest(text), false},
		{"unknown encoding", "latin2", Digest(original), Digest(text), true},
		{"wrong archive digest", "latin1", Digest([]byte("x")), Digest(text), true},
		{"wrong result digest", "latin1", Digest(original), Digest([]byte("x")), true},
	}
	for _, item := range cases {
		if got, err := VerifyReencoding(original, item.encoding, item.archive, item.reencoded, item.hasShim); err == nil || got != nil {
			t.Errorf("%s: VerifyReencoding = %q, %v", item.name, got, err)
		}
	}
}

func TestAsBuiltUsesTheRecordedReencodingOnlyForItsPath(t *testing.T) {
	original := []byte{'c', 'a', 'f', 0xE9}
	text := []byte("café")
	entry := map[string]any{
		"path":             "main.tex",
		"encoding":         "latin1",
		"sha256":           Digest(original),
		"reencoded_sha256": Digest(text),
	}
	report := shimReport(entry)
	if got := AsBuilt(original, "main.tex", report); string(got) != string(text) {
		t.Errorf("AsBuilt for the recorded path = %q", got)
	}
	if got := AsBuilt(original, "other.tex", report); string(got) != string(original) {
		t.Errorf("AsBuilt for an unrecorded path = %q", got)
	}
	if got := AsBuilt(original, "main.tex", map[string]any{}); string(got) != string(original) {
		t.Errorf("AsBuilt without records = %q", got)
	}
}

func TestDigestIsTheHexSHA256(t *testing.T) {
	const want = "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824"
	if got := Digest([]byte("hello")); got != want {
		t.Fatalf("Digest(hello) = %q", got)
	}
	if got := Digest(nil); got != "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855" {
		t.Fatalf("Digest(nil) = %q", got)
	}
}
