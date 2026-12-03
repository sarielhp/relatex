// Command printtree-dump prints the PROTOTYPE print tree of one collector pass (branch arch/proto-tree):
//
//	printtree-dump TREE GLYPHMAP
//
// TREE is a pass's entity records (pass-N.jsonl.tree.jsonl, beside the stream), GLYPHMAP its glyph map
// (pass-N.jsonl.glyphs.jsonl).
package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/sarielhp/relatex/internal/printtree"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "printtree-dump:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) != 2 {
		return errors.New("usage: printtree-dump TREE GLYPHMAP")
	}
	stream, err := os.Open(args[0])
	if err != nil {
		return err
	}
	defer func() { _ = stream.Close() }()
	entities, err := printtree.ReadEntities(stream)
	if err != nil {
		return err
	}
	glyphs, err := os.Open(args[1])
	if err != nil {
		return err
	}
	defer func() { _ = glyphs.Close() }()
	leaves, unstamped, err := printtree.ReadGlyphMap(glyphs)
	if err != nil {
		return err
	}
	printtree.Build(entities, leaves, unstamped).Dump(os.Stdout)
	return nil
}
