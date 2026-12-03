package command

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestZeroReceiptRoundTrip(t *testing.T) {
	data, err := json.Marshal(Receipt{})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte(`"exit":null`)) {
		t.Fatalf("expected a null exit in %s", data)
	}
	var decoded Receipt
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.HasExit {
		t.Fatalf("absent exit became %d after round trip", decoded.Exit)
	}
}

func TestReceiptDecodesNullableExit(t *testing.T) {
	for _, tc := range []struct {
		input   string
		exit    int64
		hasExit bool
	}{
		{`{"exit":0}`, 0, true},
		{`{"exit":2}`, 2, true},
		{`{"exit":null}`, 0, false},
		{`{}`, 0, false},
	} {
		t.Run(tc.input, func(t *testing.T) {
			r := Receipt{Exit: 9, HasExit: !tc.hasExit}
			if err := json.Unmarshal([]byte(tc.input), &r); err != nil {
				t.Fatal(err)
			}
			if r.Exit != tc.exit || r.HasExit != tc.hasExit {
				t.Fatalf("decoded Exit=%d HasExit=%t", r.Exit, r.HasExit)
			}
			var want any
			if tc.hasExit {
				want = tc.exit
			}
			if got, ok := r.Record()["exit"]; !ok || got != want {
				t.Fatalf("record exit = %v (present=%t), want %v", got, ok, want)
			}
		})
	}
}
