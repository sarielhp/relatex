package reviewpage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/figdesc"
	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/judgefile"
	"github.com/sarielhp/relatex/internal/media"
	"github.com/sarielhp/relatex/internal/mediamodel"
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

func placeReviewImage(t *testing.T, paper Paper, key string, page int64, right float64) {
	t.Helper()
	doc := paper.Doc
	write(t, filepath.Join(paper.Output, "figs", key+".png"), "display "+key)
	span := reviewSpan(doc, key)
	items := doc["assets"].(map[string]any)["items"].(map[string]any)
	asset := items[span["asset"].(string)].(map[string]any)
	size := geometry.BPToSP(100)
	placement := media.Placement(map[string]any{"page": page, "pagebox": "cropbox", "natural_width": size, "natural_height": size},
		map[string]any{"width": size, "height": size, "viewport": []any{0.0, 0.0, right, 100.0}, "clip": true}, []any{})
	id := placement["id"].(string)
	display := mediamodel.Encoded([]byte("display "+key), "image/png")
	display["placement"] = id
	asset["placements"] = map[string]any{id: placement}
	asset["representations"].(map[string]any)["display:"+id] = display
	span["placement"] = placement
}

func TestOnlyVerifiedViewsCanBeSampled(t *testing.T) {
	paper := fixture(t, 20)
	path := filepath.Join(paper.Dir, figdesc.FileName)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// Remove the whole-page evidence from just f00. Keep the judged text and digest.
	start := strings.Index(string(data), "[figs.f00]")
	write(t, path, string(data[:start])+strings.Replace(string(data[start:]), "view = \"whole\"\n", "", 1))
	placeReviewImage(t, paper, "f01", 2, 100)
	placeReviewImage(t, paper, "f02", 1, 99.995)
	reviewSpan(paper.Doc, "f03")["source"] = "renamed.png"
	session := open(t, paper)
	stale := []string{"f00", "f01", "f02", "f03"}
	for _, key := range stale {
		card := cardOf(session, key)
		if !card.Unverified || session.Apply(Answer{Card: card.ID, Action: ActionAccept}) == nil {
			t.Errorf("unverified view %s open for acceptance", key)
		}
		if card.Group != GroupStale || card.accept || card.Verdict != "" || card.Proposed != nil || card.Answer != "" {
			t.Errorf("unverified figure %+v", card)
		}
	}
	if size := len(session.pools[poolOf(session, FigureCard)]); size != 16 {
		t.Fatalf("got %d eligible figures, want 16", size)
	}
	answerSample(t, session, FigureCard, ActionAccept)
	if closed, bulkErr := session.Bulk(poolOf(session, FigureCard)); bulkErr != nil || closed != 13 {
		t.Fatalf("closed %d, error %v", closed, bulkErr)
	}
	after, err := figdesc.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range stale {
		if after.Entries[key].Provenance != figdesc.Model {
			t.Errorf("%s was accepted", key)
		}
	}
}

func TestNoFigureSamplingWithoutAnExport(t *testing.T) {
	paper := fixture(t, 8)
	paper.Doc = nil
	session := open(t, paper)
	if poolOf(session, FigureCard) != FigureCard || poolOf(session, CaptionCard) == CaptionCard {
		t.Fatalf("unexpected pools %v", session.poolNames())
	}
}

func TestExactCropCanBeReviewedButNotCarriedToAnotherPage(t *testing.T) {
	paper := fixture(t, 5)
	placeReviewImage(t, paper, "f00", 1, 99.995)
	sha := reviewSpan(paper.Doc, "f00")["asset"].(string)
	view := &figdesc.Figure{SHA256: sha, Page: 1, Box: []float64{0, 0, 99.995, 100}}
	for _, name := range []string{figdesc.FileName, judgefile.FileName} {
		path := filepath.Join(paper.Dir, name)
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		content := strings.Replace(string(data), "view = \"whole\"\nsha256 = \""+sha+"\"", "sha256 = \""+sha+"\"", 1)
		write(t, path, strings.Replace(content, sha, view.Identity(), 1))
	}
	session := open(t, paper)
	card := cardOf(session, "f00")
	if !card.accept || card.Unverified {
		t.Fatalf("exact crop was withheld: %+v", card)
	}
	if err := session.Apply(Answer{Card: card.ID, Action: ActionAccept}); err != nil {
		t.Fatal(err)
	}
	placeReviewImage(t, paper, "f00", 2, 99.995)
	again := cardOf(open(t, paper), "f00")
	if !again.Unverified || again.Group != GroupStale || again.Answer != "" || again.accept {
		t.Fatalf("answer carried over to a new page: %+v", again)
	}
}

func TestWrongDisplayedFileCannotBeSampled(t *testing.T) {
	paper := fixture(t, 7)
	write(t, filepath.Join(paper.Output, "figs", "f00.png"), "unrelated image")
	session := open(t, paper)
	card := cardOf(session, "f00")
	if card.accept || !card.Unverified || len(card.Images) != 0 || card.NoImage == "" {
		t.Errorf("unexpected review of a changed file: %+v", card)
	}
	if len(session.pools[poolOf(session, FigureCard)]) != 6 {
		t.Fatal("only the altered image should be withheld")
	}
}

func TestReviewCardChecksEverySharedView(t *testing.T) {
	paper := fixture(t, 3)
	first := figureViews(paper, &figdesc.Sidecar{})["f00"][0]
	entry := &figdesc.Entry{SHA256: first.Identity(), View: "whole", Provenance: figdesc.Model}
	second := *first
	second.Page = 2
	views := figdesc.GroupFigures([]*figdesc.Figure{first, &second})
	card := &Card{}
	card.checkView(paper.Output, entry, views)
	if !card.Unverified {
		t.Fatal("same displayed bytes allowed approval on a different page")
	}
	second.Page = 1
	card = &Card{}
	card.checkView(paper.Output, entry, views)
	if card.Unverified {
		t.Fatal("matching placements could not be reviewed")
	}
	first.Turns = 3
	card = &Card{}
	card.checkView(paper.Output, entry, []*figdesc.Figure{first})
	if !card.Unverified {
		t.Fatal("a previous orientation retained approval")
	}
}

func TestInvisibleDraftCannotEnterSampleEvenWhenJudged(t *testing.T) {
	paper := fixture(t, 10)
	const invisible = "\u200b\u200f"
	swap := func(name, from, to string) {
		t.Helper()
		path := filepath.Join(paper.Dir, name)
		text, err := os.ReadFile(path)
		if err != nil || !strings.Contains(string(text), from) {
			t.Fatal("missing fixture", name, err)
		}
		write(t, path, strings.Replace(string(text), from, to, 1))
	}
	swap(figdesc.FileName, "A figure f00.", invisible)
	swap(judgefile.FileName, judgefile.TextSHA("A figure f00.", "", ""), judgefile.TextSHA(invisible, "", ""))
	session := open(t, paper)
	card := cardOf(session, "f00")
	if !card.NeedsText || card.accept || card.Verdict != "" || card.Group != GroupEscalate || len(session.pools[poolOf(session, FigureCard)]) != 9 {
		t.Fatalf("missing text counted as reviewed: %+v", card)
	}
	for _, action := range []string{ActionAccept, ActionEdit} {
		if err := session.Apply(Answer{Card: card.ID, Action: action, Alt: invisible}); err == nil {
			t.Errorf("allowed %s", action)
		}
	}
	if err := session.Apply(Answer{Card: card.ID, Action: ActionEdit, Alt: "A square."}); err != nil {
		t.Fatal(err)
	}
	after, err := figdesc.Read(filepath.Join(paper.Dir, figdesc.FileName))
	if err != nil || after.Entries["f00"].Alt != "A square." || after.Entries["f00"].Provenance != figdesc.Author {
		t.Fatalf("repair failed: %v", err)
	}
}
