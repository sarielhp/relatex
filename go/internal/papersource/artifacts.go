package papersource

import (
	"os"

	"github.com/sarielhp/relatex/internal/printtree"
)

// printTree is the final pass's print-tree entities (decision 200: pass-N.jsonl.tree.jsonl beside the stream), nil
// when the build wrote no tree file (a collector before step E1); what reads it then declares what it cannot place.
func (s *Source) printTree() ([]printtree.Entity, error) {
	name := s.streamPath + ".tree.jsonl"
	if _, inventoried := s.manifest[name]; !inventoried {
		return nil, nil
	}
	file, err := s.openArtifact(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	entities, err := printtree.ReadEntities(file)
	if err != nil {
		return nil, failuref("Invalid print tree: %v", err)
	}
	return entities, nil
}

func (s *Source) openArtifact(name string) (*os.File, error) {
	path, err := s.artifactPath(name)
	if err != nil {
		return nil, err
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, systemError{err}
	}
	return file, nil
}

// glyphMap reads the final pass's glyph map with its print-tree columns when an area asks for it; nil when the build
// wrote none.
func (s *Source) glyphMap() printtree.Glyphs {
	name := s.streamPath + ".glyphs.jsonl"
	if _, inventoried := s.manifest[name]; !inventoried {
		return nil
	}
	return func() ([]printtree.Leaf, error) {
		path, err := s.artifactPath(name)
		if err != nil {
			return nil, printtree.GlyphArtifactError{Err: err}
		}
		file, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		defer func() { _ = file.Close() }()
		leaves, _, err := printtree.ReadGlyphMap(file)
		return leaves, err
	}
}
