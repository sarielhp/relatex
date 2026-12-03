package reviewpage

import (
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// raceSession is a queue with an open escalation, a stale verdict, an unjudged card and three
// judge-accepted cards in two sample pools.
func raceSession(t *testing.T) *Session {
	t.Helper()
	figurePool, captionPool := FigureCard+" judged by judges", CaptionCard+" judged by judges"
	session := &Session{
		options: Options{Rate: 1, Minimum: 1, Seed: 17, Scope: "race", Today: "2026-12-03", MaxFailures: 2},
		cards: []*Card{
			{ID: "0/figure/stale", Paper: "p", Kind: FigureCard, Key: "stale", Group: GroupStale},
			{ID: "0/figure/open", Paper: "p", Kind: FigureCard, Key: "open", Group: GroupUnjudged},
			{ID: "0/figure/esc", Paper: "p", Kind: FigureCard, Key: "esc", Group: GroupEscalate},
			{ID: "0/figure/a", Paper: "p", Kind: FigureCard, Key: "a", Group: GroupSample, Pool: figurePool, accept: true},
			{ID: "0/figure/b", Paper: "p", Kind: FigureCard, Key: "b", Group: GroupSample, Pool: figurePool, accept: true},
			{ID: "0/caption/c", Paper: "p", Kind: CaptionCard, Key: "c", Group: GroupSample, Pool: captionPool, accept: true},
		},
		pools: map[string][]*Card{},
	}
	session.shufflePools()
	session.addImages()
	return session
}

// TestQueueAndStatusReadEmptyAndStaleVerdicts: an open stale card and an unjudged card are counted
// and queued without inventing an answer, and the sample pools keep their cards.
func TestQueueAndStatusReadEmptyAndStaleVerdicts(t *testing.T) {
	session := raceSession(t)
	status := session.status()
	if status.Stale != 1 || status.Unjudged != 1 || status.Escalate != 1 || status.SampleID != "race-2026-12-03-11" {
		t.Fatalf("status %+v", status)
	}
	if len(status.Kinds) != 2 {
		t.Errorf("kinds %v", status.Kinds)
	}
	queue := session.queue()
	if len(queue) != len(session.cards) || queue[0].Key != "esc" || queue[1].Key != "stale" || queue[2].Key != "open" {
		t.Errorf("queue %v", queue)
	}
}

// TestSessionTokensAndStateConcurrently: token generation gives every server its own token, and
// many readers of one session see the same queue behind its lock.
func TestSessionTokensAndStateConcurrently(t *testing.T) {
	session := raceSession(t)
	server, err := NewServer(session, 4321)
	if err != nil {
		t.Fatal(err)
	}
	handler := server.Handler()

	tokens := make(chan string, 8)
	errs := make(chan error, 8)
	var wait sync.WaitGroup
	for range 8 {
		wait.Go(func() {
			other, err := NewServer(session, 4321)
			if err != nil {
				errs <- err
				return
			}
			tokens <- other.token
			for range 25 {
				request := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:4321/state", nil)
				recorder := httptest.NewRecorder()
				handler.ServeHTTP(recorder, request)
				if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"cards"`) {
					errs <- errReviewpage("state read failed")
					return
				}
				page := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:4321/", nil)
				pageRecorder := httptest.NewRecorder()
				handler.ServeHTTP(pageRecorder, page)
				if pageRecorder.Code != http.StatusOK || !strings.Contains(pageRecorder.Body.String(), server.token) {
					errs <- errReviewpage("page read failed")
					return
				}
				bad := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:4321/answer", strings.NewReader("{}"))
				badRecorder := httptest.NewRecorder()
				handler.ServeHTTP(badRecorder, bad)
				if badRecorder.Code != http.StatusForbidden {
					errs <- errReviewpage("a write without the token was allowed")
					return
				}
			}
		})
	}
	wait.Wait()
	close(tokens)
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	seen := map[string]bool{}
	for token := range tokens {
		if len(token) != 32 || seen[token] {
			t.Errorf("token %q is short or repeated", token)
		}
		if _, err := hex.DecodeString(token); err != nil {
			t.Errorf("token %q is not hexadecimal: %v", token, err)
		}
		seen[token] = true
	}
	if len(seen) != 8 {
		t.Errorf("%d distinct tokens, want 8", len(seen))
	}
}

type errReviewpage string

func (e errReviewpage) Error() string { return string(e) }
