package browser

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/sarielhp/relatex/internal/stagefail"
)

// attempts is how often a check runs before a browser that times out or cannot be reached is
// given up: the first try and two retries, each on a fresh connection and context.
const attempts = 3

// backoff is the pause before each retry.
var backoff = []time.Duration{2 * time.Second, 6 * time.Second}

// transientFailures begin the messages of failures a fresh connection can cure: timeouts, a
// lost connection, an endpoint that is waking up or was restarted.
var transientFailures = []string{"Timed out waiting", "browser connection lost", "browser endpoint unavailable",
	"Browser process did not produce websocket url"}

// Session is the browser a check ran on, for its evidence.
type Session struct {
	Version  string
	Endpoint string
	Attempts int
}

// Evidence returns the session fields of a browser report.
func (s Session) Evidence() map[string]any {
	return toCanonMap(sessionEvidenceWire{Browser: s.Version, BrowserEndpoint: s.Endpoint, BrowserAttempts: int64(s.Attempts)})
}

// Unavailable is a browser that timed out or could not be reached on every attempt.
type Unavailable struct {
	Endpoint string
	Reason   string
	attempts int
}

func (u *Unavailable) Error() string {
	return fmt.Sprintf("%s browser unavailable after %d attempts: %s", u.Endpoint, u.attempts, u.Reason)
}

func transient(message string) bool {
	for _, start := range transientFailures {
		if strings.HasPrefix(message, start) {
			return true
		}
	}
	return false
}

// withPage runs work on a fresh page that serves root, as the configured browser allows (a
// session slot held meanwhile). A transient failure is retried with backoff on a new connection;
// any other failure is raised as it is.
func withPage[T any](root string, work func(*connection) T) (T, Session, error) {
	return withSizedPage(root, servedSize(root), work)
}

// withSizedPage is withPage for a page of size bytes, which sets its deadline (stage.go).
func withSizedPage[T any](root string, size int64, work func(*connection) T) (T, Session, error) {
	settings, _ := current()
	for attempt := 1; ; attempt++ {
		if attempt > 1 {
			time.Sleep(backoff[attempt-2])
		}
		result, session, err := attemptPage(settings, root, size, open, work)
		if err == nil {
			session.Attempts = attempt
			return result, session, nil
		}
		if errors.Is(err, errUnsupported) {
			fail("%v", err)
		}
		if attempt == attempts || errors.Is(err, errStageExpired) {
			var zero T
			return zero, Session{Endpoint: settings.kind(), Attempts: attempt}, &Unavailable{Endpoint: settings.kind(), Reason: err.Error(), attempts: attempt}
		}
	}
}

// attemptPage is one attempt: a transient failure is returned, any other one raised. A watchdog closes
// the connection at the stage's deadline (stage.go), and the attempt then fails with the timeout.
func attemptPage[T any](settings Settings, root string, size int64, openBrowser func(Settings) (*connection, error), work func(*connection) T) (result T, session Session, err error) {
	held, err := acquireSlot(settings)
	if err != nil {
		return result, session, err
	}
	defer held.release()
	dog := startWatchdog(newStagePlan(int(size/pageBytes), busyFraction))
	defer dog.halt()
	browser, err := openBrowser(settings)
	if err != nil {
		return result, session, err
	}
	dog.attach(browser)
	defer func() {
		browser.close()
		value := recover()
		if value == nil {
			return
		}
		message, ok := failureMessage(value)
		if !ok {
			panic(value)
		}
		if expired := dog.expired(); expired != nil {
			err = expired
			return
		}
		if !transient(message) {
			panic(value)
		}
		err = errors.New(message)
	}()
	browser.serve(root)
	session = Session{Version: browser.version, Endpoint: settings.kind()}
	return work(browser), session, nil
}

// Fatal marks a verification refusal that must fail the export. Other returned errors leave it unverified.
type Fatal struct{ Cause error }

// Error returns the original verification message.
func (f *Fatal) Error() string { return f.Cause.Error() }

// Unwrap exposes the original refusal, including its lookup classification.
func (f *Fatal) Unwrap() error { return f.Cause }

// Differs is a safe page that is not the document's in some way: the export is delivered, and the difference reported.
type Differs struct{ Cause error }

// Error returns the check's message.
func (d *Differs) Error() string { return d.Cause.Error() }

// Unwrap exposes the check's failure.
func (d *Differs) Unwrap() error { return d.Cause }

// judged turns a check's failure into the returned error: Differs once the page is known to be safe, else Fatal.
func judged(err *error, safe *bool) {
	switch value := recover().(type) {
	case nil:
	case unsafePage:
		*err = &Fatal{value.Failure}
	default:
		if *safe {
			*err = &Differs{refusalError(value)}
			return
		}
		*err = &Fatal{refusalError(value)}
	}
}

func refusalError(value any) error {
	switch cause := value.(type) {
	case stagefail.Failure:
		return cause
	case stagefail.ReturnedArgumentError:
		return cause
	case stagefail.ArgumentError:
		return stagefail.ReturnedArgumentError{ArgumentError: cause}
	default:
		panic(value)
	}
}
