package a11ylint

import (
	"maps"
	"slices"

	"github.com/sarielhp/relatex/internal/figdesc"
)

// withSilentMembers is the sidecar as the lint reads it: in a figure described as a whole (decision 256) only the picture its entry is
// named after needs a text, so each other picture counts as silent. A picture that also stands elsewhere, by itself, still needs one.
func withSilentMembers(sidecar *figdesc.Sidecar, figures []*figdesc.Figure) *figdesc.Sidecar {
	alone := map[string]bool{}
	for _, figure := range figures {
		if !figure.Whole() {
			alone[figure.Key] = true
		}
	}
	silent := map[string]*figdesc.Entry{}
	for _, figure := range figures {
		if !figure.Whole() {
			continue
		}
		for _, member := range figure.Members() {
			if key := member.Key; key != figure.Key && !alone[key] && (sidecar == nil || sidecar.Entries[key] == nil) {
				silent[key] = &figdesc.Entry{Key: key, Decorative: true, Provenance: figdesc.Group}
			}
		}
	}
	if len(silent) == 0 {
		return sidecar
	}
	view := figdesc.Sidecar{}
	if sidecar != nil {
		view = *sidecar
		maps.Copy(silent, sidecar.Entries)
	}
	view.Entries = silent
	return &view
}

// describedAt are the places where a missing description of the figure is reported: all of them, or the first one of the picture a whole
// figure is named after.
func describedAt(figure *figdesc.Figure) []figdesc.Place {
	if !figure.Whole() {
		return figure.Places
	}
	index := slices.IndexFunc(figure.Members(), func(member *figdesc.Figure) bool { return member.Key == figure.Key && len(member.Places) > 0 })
	if index < 0 {
		return nil
	}
	return figure.Members()[index].Places[:1]
}
