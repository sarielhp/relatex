package figdesc

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
)

// ViewConfirmation identifies the exact stale text and view the author can
// confirm individually. A sampled verdict cannot be transferred to a new view.
func (f *Figure) ViewConfirmation(entry *Entry) string {
	if entry == nil || entry.Key != f.Key || entry.Decorative || Normalize(entry.Alt) == "" ||
		len(f.IDs) != 1 || entry.Provenance == Sampled || entry.SHA256 == "" || entry.Matches(f.Identity()) ||
		f.SHA256 == "" || f.DisplaySHA256 == "" || f.FromSource() || f.FromMacro() {
		return ""
	}
	data, err := json.Marshal([]any{"confirm-view-1", entry, f.Identity(), f.DisplaySHA256, f.Turns, f.Caption, f.Context, f.Panel})
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

// ConfirmView records one author's confirmation, after rereading both the
// sidecar and the selected product. Ordinary acceptance and import never
// change the recorded view of an existing draft.
func (s *Sidecar) ConfirmView(figures []*Figure, product, token, date string) (string, error) {
	var found *Figure
	for _, figure := range figures {
		if token == "" || figure.ViewConfirmation(s.Entries[figure.Key]) != token {
			continue
		}
		if found != nil {
			return "", errors.New("more than one matching figure for this confirmation")
		}
		found = figure
	}
	if found == nil {
		return "", errors.New("no matching description and view in this export. Run relatex alt review again")
	}
	if _, ok := found.VerifiedDisplay(product); !ok {
		return "", fmt.Errorf("figure %s has a missing or changed display file. Convert and review again", found.Key)
	}
	key, identity := found.Key, found.Identity()
	view := ""
	if identity == found.SHA256 {
		view = "whole"
	}
	if err := s.setField(s.table(figuresTable, key), "sha256", identity); err != nil {
		return "", err
	}
	if err := s.setField(s.table(figuresTable, key), "view", view); err != nil {
		return "", err
	}
	provenance := s.Entries[key].Provenance
	if provenance == Model {
		provenance = Reviewed
	}
	return key, s.mark(key, provenance, date)
}
