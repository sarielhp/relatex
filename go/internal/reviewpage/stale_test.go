package reviewpage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/figdesc"
)

// withUnjudged adds a model draft the judge round never covered to the fixture's alt.toml.
func withUnjudged(t *testing.T, paper Paper) {
	t.Helper()
	path := filepath.Join(paper.Dir, figdesc.FileName)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	extra := "\n[figs.f-unjudged]\nalt = \"A figure nobody judged.\"\nprovenance = \"model\"\nsha256 = \"sha-f-unjudged\"\n"
	write(t, path, string(data)+extra)
}

func cardOf(session *Session, key string) *Card {
	for _, card := range session.cards {
		if card.Key == key {
			return card
		}
	}
	return nil
}

// A draft with no verdict is "unjudged" and one whose verdict judged another text is "stale": plain review cards that
// show no verdict, sit in no sample pool, are counted on their own and are never reached by a bulk accept.
func TestStaleAndUnjudgedCardsAreOnlyReviewCards(t *testing.T) {
	paper := fixture(t, 20)
	withUnjudged(t, paper)
	session := open(t, paper)
	stale, unjudged := cardOf(session, "f-stale"), cardOf(session, "f-unjudged")
	if stale.Group != GroupStale || unjudged.Group != GroupUnjudged {
		t.Fatalf("groups %q %q", stale.Group, unjudged.Group)
	}
	for _, card := range []*Card{stale, unjudged} {
		if card.Verdict != "" || card.accept || card.Proposed != nil || card.Reason == "" {
			t.Errorf("%s shows a verdict or joins the pool: %+v", card.Key, card)
		}
	}
	if !strings.Contains(stale.Reason, "older") || !strings.Contains(unjudged.Reason, "not seen") {
		t.Errorf("reasons: %q / %q", stale.Reason, unjudged.Reason)
	}
	if status := session.status(); status.Stale != 1 || status.Unjudged != 1 || status.Escalate != 0 {
		t.Errorf("status %+v", status)
	}
	if size := len(session.pools[poolOf(session, FigureCard)]); size != 20 {
		t.Errorf("pool holds %d cards, want 20", size)
	}
	answerSample(t, session, FigureCard, ActionAccept)
	if _, err := session.Bulk(poolOf(session, FigureCard)); err != nil {
		t.Fatal(err)
	}
	sidecar, err := figdesc.Read(filepath.Join(paper.Dir, figdesc.FileName))
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"f-stale", "f-unjudged"} {
		if provenance := sidecar.Entries[key].Provenance; provenance != figdesc.Model {
			t.Errorf("%s is %q after the bulk accept, want model", key, provenance)
		}
	}
}

// The author's own accept of a stale card is the author's review, and it does not turn the old verdict into a current
// accept: after a restart the card is still outside the pool.
func TestAnsweredStaleCardStaysOutOfThePool(t *testing.T) {
	paper := fixture(t, 20)
	session := open(t, paper)
	stale := cardOf(session, "f-stale")
	if err := session.Apply(Answer{Card: stale.ID, Action: ActionAccept}); err != nil {
		t.Fatal(err)
	}
	reopened := open(t, paper)
	again := cardOf(reopened, "f-stale")
	if again.accept || again.Group == GroupSample || again.Answer != ActionAccept {
		t.Errorf("after the answer: group %q accept %v answer %q", again.Group, again.accept, again.Answer)
	}
	if size := len(reopened.pools[poolOf(reopened, FigureCard)]); size != 20 {
		t.Errorf("pool holds %d cards, want 20", size)
	}
}
