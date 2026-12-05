package papersource

import (
	"errors"
	"path/filepath"
	"strings"

	"github.com/sarielhp/relatex/internal/authorhints"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// authorHints reads the author's hints (decision 122) from the paper's sources and relatex/hints.json;
// nil when the caller gives no reader, and a file that cannot be read is reported, never dropped
// silently. The speech and alt sections share the one read, so its precedence holds for both.
func (s *Source) authorHints() (*authorhints.Hints, error) {
	if s.hints == nil {
		return nil, nil
	}
	hints, err := s.readHints()
	if err != nil {
		if invalidContract, ok := errors.AsType[hintsContractError](err); ok {
			return nil, invalidContract.error
		}
		s.diagnostics.Add("source.author_hints_unread",
			"the author's hints were not read, so no speech or alt hint applies: "+err.Error(), nil)
		return nil, nil
	}
	return hints, nil
}

// addSpeechHints keeps the author's speech hints (decision 122) in the document, where
// mathintent.MacrosOf gives them to the formulas' intent. A paper without hints keeps no field.
func (s *Source) addSpeechHints(document *paperdoc.Document, hints *authorhints.Hints) {
	if hints == nil {
		return
	}
	speech := make(map[string]string, len(hints.Sections["speech"]))
	for key, hint := range hints.Sections["speech"] {
		speech[key] = hint.Value
	}
	if len(speech) > 0 {
		setDocumentStringMap(document, "math_speech", speech)
	}
}

// addColourAttestations keeps the author's colour-caption attestations (decision 188) in the
// document, where the accessibility report's use_of_color check reads them; a paper without any
// keeps no field.
func (s *Source) addColourAttestations(document *paperdoc.Document, hints *authorhints.Hints) {
	if hints == nil {
		return
	}
	attested := make(map[string]string, len(hints.Sections[authorhints.ColourCaptionsSection]))
	for key, hint := range hints.Sections[authorhints.ColourCaptionsSection] {
		attested[key] = strings.TrimSpace(hint.Value)
	}
	if len(attested) > 0 {
		setDocumentStringMap(document, "colour_captions", attested)
	}
}

// readHints reads the paper's hint comments and relatex/hints.json against the hints schema.
func (s *Source) readHints() (*authorhints.Hints, error) {
	return readAuthorHints(s.Root, filepath.Join(s.directory, "input", "files"), s.main, s.hints)
}
