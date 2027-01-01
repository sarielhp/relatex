package pipeline

import (
	"testing"

	"github.com/sarielhp/relatex/internal/engine"
)

func TestHostGivenAndExportHost(t *testing.T) {
	const given = "../s//:.:"

	if got := hostGiven(nil); got != "" {
		t.Errorf("hostGiven(nil) = %q, want empty", got)
	}
	if got := hostGiven(&engine.Host{Given: given}); got != given {
		t.Errorf("hostGiven(host) = %q, want %q", got, given)
	}
	if got := exportHost(""); got != nil {
		t.Errorf("exportHost(empty) = %#v, want nil", got)
	}
	got := exportHost(given)
	if got == nil {
		t.Fatal("exportHost(given) returned nil")
	}
	if got.Given != given {
		t.Errorf("exportHost(given).Given = %q, want %q", got.Given, given)
	}
	if len(got.SearchPath) != 0 {
		t.Errorf("exportHost(given).SearchPath = %v, want empty", got.SearchPath)
	}
}
