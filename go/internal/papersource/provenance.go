package papersource

import (
	"os"
	"path/filepath"

	"github.com/sarielhp/relatex/internal/artifacts"
)

// Provenance returns the evidence and consumer identities after inspecting the stream.
func (s *Source) Provenance() (Provenance, error) {
	if s.streamPath == "" {
		return Provenance{}, failuref("Paper stream must be inspected first")
	}
	if err := s.verifyArtifacts(); err != nil {
		return Provenance{}, err
	}
	version, err := s.version()
	if err != nil {
		return Provenance{}, err
	}
	files, err := artifacts.ReadFileManifest(s.Root, "lib", "tex", "schemas", "profiles", "test")
	if err != nil {
		return Provenance{}, err
	}
	var pdfPageCount any
	if s.pageCountProof != nil {
		pdfPageCount = s.pageCountProof.Raw
	}
	return Provenance{
		ID:                     s.selected.ID,
		Draw:                   s.selected.Draw,
		Qualified:              false,
		ArtifactManifestSHA256: digest(s.manifestBytes),
		StreamSHA256:           s.manifest[s.streamPath],
		InspectionSHA256:       s.inspectionSHA,
		InputSHA256:            s.inputSHA,
		ArchiveSHA256:          s.selected.ZipSHA256,
		PDFPageCount:           pdfPageCount,
		TablePaintDirectory:    s.tablePaintDir,
		SourceFontsDirectory:   s.sourceFontsDir,
		TextPaintDirectory:     s.textPaintDir,
		Producer:               s.producer,
		Consumer:               ConsumerProvenance{Version: version, Files: files},
		Scope:                  "Historical probe reinspection; no current engine qualification or complete-paper acceptance implied",
	}, nil
}

func (s *Source) version() (string, error) {
	bytes, err := os.ReadFile(filepath.Join(s.Root, "VERSION"))
	if err != nil {
		return "", systemError{err}
	}
	return stripText(string(bytes)), nil
}
