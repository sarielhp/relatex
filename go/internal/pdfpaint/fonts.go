package pdfpaint

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"strconv"

	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/paintmodel"
)

// captureFonts is PDFTableFonts#capture.
func captureFonts(pdf string, glyphs []paintmodel.NativeGlyphInput, directory string) (*FontEvidence, paintmodel.FontProof, error) {
	if exists(directory) {
		fail("Table font output exists")
	}
	mkdir(directory)
	required, err := paintmodel.FontRequirements(glyphs)
	if err != nil {
		return nil, paintmodel.FontProof{}, err
	}
	found := map[string]FontBinding{}
	if required.Len() > 0 {
		_, inventory := fontInventory(pdf, filepath.Join(directory, "pdf"))
		for _, name := range required.Keys() {
			entry, _ := required.Get(name)
			binding, err := bindFont(entry, inventory, directory)
			if err != nil {
				return nil, paintmodel.FontProof{}, err
			}
			found[name] = binding
		}
	}
	return finalizeFontProof(&FontEvidence{PDFSHA256: command.FileDigest(pdf), Bindings: found}, glyphs, filepath.Join(directory, "fonts.json"))
}

func bindFont(entry paintmodel.Requirement, inventory objects, directory string) (FontBinding, error) {
	name := paintmodel.FontName(entry.Font)
	candidates := collectFaces(inventory, name, false)
	var source *FontSource
	if len(candidates) == 0 {
		sum := sha256.Sum256([]byte(entry.Font))
		path := filepath.Join(directory, "source-"+hex.EncodeToString(sum[:])[:16])
		mkdir(path)
		source = resolveFontSource(entry.Font, entry.Slots, path)
		name = paintmodel.FontName(source.PostScriptName)
		candidates = collectFaces(inventory, name, true)
	}
	slots := make([]string, len(entry.Slots))
	for index, slot := range entry.Slots {
		slots[index] = strconv.FormatInt(slot, 10)
	}
	binding := FontBinding{NativeFont: entry.Font, PDFFont: name, Source: source, Faces: candidates, Slots: slots}
	if err := binding.validate(); err != nil {
		return FontBinding{}, err
	}
	return binding, nil
}
