package reviewpage

import (
	"bytes"
	"fmt"

	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/figdesc"
	"github.com/sarielhp/relatex/internal/judgefile"
)

type reviewImage struct {
	path, digest string
}

// checkCurrent guards the files an open session would rewrite. In particular,
// confirming one view offline must not be undone by saving a different card.
// For a bulk action check the full sample and its targets before any write.
func (s *Session) checkCurrent(cards []*Card) error {
	checked := map[int]bool{}
	for _, card := range cards {
		paper := s.papers[card.paper]
		if !checked[card.paper] {
			if err := paper.checkFiles(); err != nil {
				return err
			}
			checked[card.paper] = true
		}
		for _, image := range card.files {
			digest, err := command.DigestFile(image.path)
			if err != nil || digest != image.digest {
				return fmt.Errorf("picture for %s changed or disappeared. Restart the review", card.Key)
			}
		}
	}
	return nil
}

func (p *paperFiles) checkFiles() error {
	sidecar, err := figdesc.Read(p.sidecar.Path)
	if err != nil || !bytes.Equal(sidecar.Bytes(), p.sidecar.Bytes()) {
		return fmt.Errorf("%s changed or is unreadable. Restart the review", p.sidecar.Path)
	}
	judged, err := judgefile.Read(p.judged.Path)
	if err != nil || !bytes.Equal(judged.Bytes(), p.judged.Bytes()) {
		return fmt.Errorf("%s changed or is unreadable. Restart the review", p.judged.Path)
	}
	return nil
}
