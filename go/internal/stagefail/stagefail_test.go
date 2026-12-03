package stagefail

import (
	"errors"
	"testing"
)

func TestFailAndRecover(t *testing.T) {
	run := func(shouldFail bool) (err error) {
		defer Recover(&err)
		if shouldFail {
			Fail("bad input: %s", "x")
		}
		return nil
	}
	if err := run(false); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	err := run(true)
	if err == nil || err.Error() != "bad input: x" {
		t.Fatalf("got %v, want bad input: x", err)
	}
	var failure Failure
	ok := errors.As(err, &failure)
	if !ok || failure.Lookup {
		t.Fatalf("unexpected failure value: %#v", err)
	}
}

func TestRecoverPassesThroughNonFailurePanics(t *testing.T) {
	defer func() {
		if recovered := recover(); recovered != "boom" {
			t.Fatalf("expected boom panic to propagate, got %v", recovered)
		}
	}()
	_ = func() (err error) {
		defer Recover(&err)
		panic("boom")
	}()
}

func TestRaiseArgument(t *testing.T) {
	defer func() {
		recovered := recover()
		arg, ok := recovered.(ArgumentError)
		if !ok || arg.Message != "invalid float: \"x\"" {
			t.Fatalf("unexpected recovered value: %#v", recovered)
		}
	}()
	RaiseArgument("invalid float: %q", "x")
}

func TestHandle(t *testing.T) {
	var err error
	Handle(Failure{Message: "missing", Lookup: true}, &err)
	var f Failure
	ok := errors.As(err, &f)
	if !ok || !f.Lookup || f.Error() != "missing" {
		t.Fatalf("unexpected handled error: %#v", err)
	}
}
