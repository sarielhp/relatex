package papersource

import "github.com/sarielhp/relatex/internal/command"

// runStreamInspectors runs the stream's math, reading, citation and semantic passes concurrently
// and preserves the stage's trace ordering and precedence of refusals.
func runStreamInspectors(runRetention, runCitations, runSemantics, runObserved func() error) error {
	retention := beside(runRetention)
	observed := beside(runObserved)
	citations := beside(runCitations)
	semantics := beside(runSemantics)

	if err := retention(); err != nil {
		return err
	}
	command.Trace("reconcile: math retention")
	if err := citations(); err != nil {
		return err
	}
	command.Trace("reconcile: citations")
	if err := observed(); err != nil {
		return err
	}
	if err := semantics(); err != nil {
		return err
	}
	command.Trace("reconcile: reading")
	return nil
}

// beside runs a pass and returns its error when joined. An unexpected panic in a
// dependency still reaches the caller on the joining goroutine.
func beside(work func() error) func() error {
	type result struct {
		err        error
		unexpected any
	}
	done := make(chan result, 1)
	go func() {
		var err error
		defer func() { done <- result{err: err, unexpected: recover()} }()
		err = work()
	}()
	return func() error {
		out := <-done
		if out.unexpected != nil {
			panic(out.unexpected)
		}
		return out.err
	}
}
