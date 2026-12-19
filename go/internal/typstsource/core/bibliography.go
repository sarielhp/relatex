package core

// Bibliography is what the writer reads of the bibliography construct's state (decision 204: a unit owns its
// state; the others read it through a narrow interface on the Ctx): whether Pergamon prints the bibliography
// (decision 172), and whether it prints the given block. The construct installs its state as Ctx.Bibliography
// and reads it back as its own type.
type Bibliography interface {
	Styled() bool
	StyledBlock(id string) bool
}

// noBibliography is the Ctx's Bibliography before the construct installs one: nothing is styled.
type noBibliography struct{}

func (noBibliography) Styled() bool            { return false }
func (noBibliography) StyledBlock(string) bool { return false }
