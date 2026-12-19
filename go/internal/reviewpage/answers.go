package reviewpage

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"

	"github.com/sarielhp/relatex/internal/authordir"
	"github.com/sarielhp/relatex/internal/figdesc"
	"github.com/sarielhp/relatex/internal/judgefile"
)

// Actions on a card.
const (
	ActionAccept = "accept"
	ActionEdit   = "edit"
	ActionReject = "reject"
)

// Answer is the author's answer to one card: the action and, for an edit, the new texts.
type Answer struct {
	Card    string `json:"card"`
	Action  string `json:"action"`
	Alt     string `json:"alt"`
	Long    string `json:"long"`
	Details string `json:"details"`
	Caption string `json:"caption"`
}

// Apply writes an answer where it belongs and records it in judge.toml. A figure: accept marks the
// draft reviewed (relatex alt accept), edit makes the new text the author's, reject leaves the draft
// a draft for redrafting. A caption: accept attests it in hints.json (the author's own word, decision
// 188), edit records the author's rewording (relatex cannot edit the source), reject leaves it a gap.
func (s *Session) Apply(answer Answer) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	card := s.card(answer.Card)
	if card == nil {
		return errors.New("no such card: " + answer.Card)
	}
	if card.Unverified {
		return errors.New("cannot review a description without a matching exported figure view")
	}
	if card.Answer != "" {
		return errors.New("card " + card.ID + " is answered already (" + card.Answer + ")")
	}
	if err := s.checkCurrent([]*Card{card}); err != nil {
		return err
	}
	paper := s.papers[card.paper]
	var err error
	switch {
	case answer.Action != ActionAccept && answer.Action != ActionEdit && answer.Action != ActionReject:
		return errors.New("an answer is accept, edit or reject")
	case card.Kind == FigureCard:
		err = s.answerFigure(paper, card, answer)
	default:
		err = s.answerCaption(paper, card, answer)
	}
	if err != nil {
		return err
	}
	return s.record(paper, card, answer)
}

func (s *Session) answerFigure(paper *paperFiles, card *Card, answer Answer) error {
	switch answer.Action {
	case ActionAccept:
		if _, err := paper.sidecar.Accept(card.Key, s.options.Today); err != nil {
			return err
		}
	case ActionEdit:
		entry := *paper.sidecar.Entries[card.Key]
		entry.Alt, entry.Long, entry.Details = answer.Alt, answer.Long, answer.Details
		if !figdesc.HasText(entry.Alt) {
			return errors.New("an edited description needs its alt text")
		}
		if err := paper.sidecar.Adopt(entry, s.options.Today); err != nil {
			return err
		}
	default:
		return nil
	}
	return paper.sidecar.Write()
}

func (s *Session) answerCaption(paper *paperFiles, card *Card, answer Answer) error {
	if answer.Action != ActionAccept {
		return nil
	}
	return attest(paper.Dir, map[string]any{card.Key: card.sha})
}

// record notes the answer in judge.toml and on the card.
func (s *Session) record(paper *paperFiles, card *Card, answer Answer) error {
	verdicts := paper.judged.Figures
	if card.Kind == CaptionCard {
		verdicts = paper.judged.Captions
	}
	verdict := verdicts[card.Key]
	// An answer on a card without a current verdict never keeps an old one: the stale verdict would read as the
	// judges' accept of this text on the next start and count the card in a sample pool.
	if verdict == nil || verdict.SHA256 != card.sha || card.Group == GroupStale || card.Group == GroupUnjudged {
		verdict = &judgefile.Verdict{Key: card.Key, SHA256: card.sha, Verdict: judgefile.Escalate,
			Reason: "answered without a current verdict", Proposed: map[string]string{}}
		verdicts[card.Key] = verdict
	}
	verdict.Author, verdict.AuthorDate = answer.Action, s.options.Today
	if card.Kind == CaptionCard && answer.Action == ActionEdit {
		verdict.AuthorText = strings.TrimSpace(answer.Caption)
	}
	paper.judged.Path = filepath.Join(paper.Dir, judgefile.FileName)
	if err := paper.judged.Write(); err != nil {
		return err
	}
	card.Answer = answer.Action
	return nil
}

// Bulk closes a kind's judge-accepted cards outside its sample once the sample is clean: drafts get
// provenance sampled, captions a sampled attestation, each naming the judges and the sample. It
// returns how many it closed.
func (s *Session) Bulk(kind string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if status := s.kindStatus(kind); !status.Clean {
		return 0, fmt.Errorf("the %s sample is not clean yet: %d of %d answered, %d failed", kind, status.Answered, status.Sample, status.Failures)
	}
	if err := s.checkCurrent(s.pools[kind]); err != nil {
		return 0, err
	}
	closed := 0
	for _, card := range s.bulkTargets(kind) {
		paper := s.papers[card.paper]
		marked, err := s.close(paper, card)
		if err != nil {
			return closed, fmt.Errorf("%s %s: %w", card.Paper, card.Key, err)
		}
		closed += boolCount(marked)
	}
	return closed, nil
}

// close marks one card sampled where the checks read it.
func (s *Session) close(paper *paperFiles, card *Card) (bool, error) {
	judges := paper.judged.Models
	if verdict := paper.judged.Verdict(card.Kind == CaptionCard, card.Key); verdict != nil && verdict.Judges != "" {
		judges = verdict.Judges // a verdict of a substitute pair names its own judges
	}
	if strings.TrimSpace(judges) == "" {
		return false, errors.New("judge.toml names no judges")
	}
	if card.Kind == CaptionCard {
		err := attest(paper.Dir, map[string]any{card.Key: map[string]any{"sha256": card.sha, "kind": "sampled", "judges": judges, "sample": s.sampleID()}})
		card.Answer = "sampled"
		return err == nil, err
	}
	marked, err := paper.sidecar.MarkSampled(card.Key, s.options.Today, judges, s.sampleID())
	if err != nil || !marked {
		return false, err
	}
	card.Answer = "sampled"
	return true, paper.sidecar.Write()
}

// attest writes colour-caption attestations into the paper's relatex/hints.json, keeping its other
// sections and entries.
func attest(directory string, entries map[string]any) error {
	path := filepath.Join(directory, authordir.Hints)
	hints := map[string]any{}
	data, err := os.ReadFile(path)
	switch {
	case err == nil:
		if decodeErr := json.Unmarshal(data, &hints); decodeErr != nil {
			return fmt.Errorf("%s: %w", authordir.Hints, decodeErr)
		}
	case !errors.Is(err, os.ErrNotExist):
		return err
	}
	captions, _ := hints["colour_captions"].(map[string]any)
	if captions == nil {
		captions = map[string]any{}
	}
	maps.Copy(captions, entries)
	hints["colour_captions"] = captions
	out, err := json.MarshalIndent(hints, "", "  ")
	if err != nil {
		return err
	}
	if err := authordir.Ensure(path); err != nil {
		return err
	}
	return os.WriteFile(path, append(out, '\n'), 0o644)
}

func (s *Session) card(id string) *Card {
	for _, card := range s.cards {
		if card.ID == id {
			return card
		}
	}
	return nil
}
