package reviewpage

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/sarielhp/relatex/internal/figdesc"
	"github.com/sarielhp/relatex/internal/judgefile"
)

func TestOpenReviewKeepsExternalEdits(t *testing.T) {
	for _, file := range []string{figdesc.FileName, judgefile.FileName} {
		t.Run(file, func(t *testing.T) {
			paper := fixture(t, 12)
			session := open(t, paper)
			answerSample(t, session, FigureCard, ActionAccept)
			path := filepath.Join(paper.Dir, file)
			before, readErr := os.ReadFile(path)
			if readErr != nil {
				t.Fatal(readErr)
			}
			extra := "\n[figs.new]\nalt = \"Added elsewhere.\"\n"
			if file == judgefile.FileName {
				extra = "\n[figs.new]\nsha256 = \"new\"\nverdict = \"accept\"\n"
			}
			current := string(before) + extra
			write(t, path, current)
			if err := session.Apply(Answer{Card: cardOf(session, "f-revise").ID, Action: ActionAccept}); err == nil {
				t.Fatal("individual answer overlooked the external edit")
			}
			if closed, err := session.Bulk(poolOf(session, FigureCard)); err == nil || closed != 0 {
				t.Fatalf("bulk closed %d after external edit, error %v", closed, err)
			}
			after, err := os.ReadFile(path)
			if err != nil || string(after) != current {
				t.Fatalf("lost an external edit to %s: %v", path, err)
			}
		})
	}
}

func TestReviewDetectsDisplayChangedAfterOpening(t *testing.T) {
	paper := fixture(t, 12)
	session := open(t, paper)
	server, serverErr := NewServer(session, 4321)
	if serverErr != nil {
		t.Fatal(serverErr)
	}
	pool := poolOf(session, FigureCard)
	answerSample(t, session, FigureCard, ActionAccept)
	targets := session.bulkTargets(pool)
	card := targets[len(targets)-1]
	read := func() *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:4321"+card.Images[0], nil)
		server.Handler().ServeHTTP(recorder, request)
		return recorder
	}
	if response := read(); response.Code != http.StatusOK || response.Body.String() != card.Key {
		t.Fatalf("failed to serve original picture: %d %q", response.Code, response.Body)
	}
	write(t, filepath.Join(paper.Output, "figs", card.Key+".png"), "replacement")
	if response := read(); response.Code != http.StatusConflict {
		t.Fatalf("changed picture returned %d", response.Code)
	}
	if err := session.Apply(Answer{Card: card.ID, Action: ActionAccept}); err == nil {
		t.Fatal("accepted a changed picture")
	}
	if closed, err := session.Bulk(pool); err == nil || closed != 0 {
		t.Fatalf("bulk closed %d, error %v", closed, err)
	}
	sidecar, err := figdesc.Read(filepath.Join(paper.Dir, figdesc.FileName))
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range targets {
		if sidecar.Entries[target.Key].Provenance != figdesc.Model {
			t.Errorf("partial bulk update to %s", target.Key)
		}
	}
}
