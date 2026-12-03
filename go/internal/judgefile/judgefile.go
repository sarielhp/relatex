// Package judgefile reads and writes relatex/judge.toml (decision 202): the verdicts of an AI review
// round on the figure descriptions (alt.toml drafts) and on the captions that name colours, which
// `relatex review` shows the author. No check reads it: a verdict closes nothing until the author
// answers on the review page. A verdict holds only for the figure, draft text or caption it judged
// (their sha256), so a changed figure, draft or caption voids it.
package judgefile

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/authordir"
	"github.com/sarielhp/relatex/internal/figdesc"
)

// FileName is the verdict file, relative to the paper directory.
const FileName = authordir.Judge

// Verdicts of a judged item.
const (
	Accept   = "accept"   // both judges found no material error
	Revise   = "revise"   // a confirmed error; a corrected text may be proposed
	Escalate = "escalate" // the judges disagree or could not read the figure
)

// Author's answers on the review page, recorded here; an accept is also written where the checks read it
// (alt.toml, hints.json).
const (
	Accepted = "accept" // the author accepted it on the review page (also recorded in alt.toml or hints.json)
	Rejected = "reject" // the author rejected the draft or caption: redraft or reword it
	Edited   = "edit"   // the author reworded a caption (relatex cannot edit the source)
)

var (
	judgeKeys   = []string{"models", "tool", "judged"}
	figureKeys  = []string{"sha256", "text_sha256", "verdict", "judges", "reason", "proposed_alt", "proposed_long", "proposed_details", "proposed_level", "author", "author_date"}
	captionKeys = []string{"sha256", "verdict", "judges", "reason", "proposed_caption", "author", "author_caption", "author_date"}
	verdicts    = []string{Accept, Revise, Escalate}
	answers     = []string{"", Accepted, Rejected, Edited}
)

// Verdict is the judges' verdict on one item and the author's answer, if any, recorded here.
type Verdict struct {
	Key        string
	SHA256     string // the figure's sha256 (figures) or the caption's (captions)
	TextSHA256 string // figures: TextSHA of the draft judged
	Verdict    string
	Judges     string // the two models of this verdict when they differ from [judge] models (a substitute pair)
	Reason     string
	Proposed   map[string]string // proposed_alt, _long, _details and _level (the failsafe ladder's rung) for figures, or proposed_caption, by field name
	Author     string            // Accepted, Rejected or Edited, else ""
	AuthorText string            // captions: the author's rewording
	AuthorDate string
}

// File is a read judge.toml.
type File struct {
	Path     string
	Models   string
	Tool     string
	Judged   string
	Figures  map[string]*Verdict
	Captions map[string]*Verdict
}

// TextSHA is the sha256 of a draft's texts as judged: alt, long and details, one per line, exactly as alt.toml holds them.
func TextSHA(alt, long, details string) string {
	sum := sha256.Sum256([]byte(alt + "\n" + long + "\n" + details))
	return hex.EncodeToString(sum[:])
}

// Read reads the file at path; a missing file is an empty one.
func Read(path string) (*File, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return &File{Path: path, Figures: map[string]*Verdict{}, Captions: map[string]*Verdict{}}, nil
	}
	if err != nil {
		return nil, err
	}
	file, err := Parse(string(data))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	file.Path = path
	return file, nil
}

// Parse reads judge.toml's text strictly: an unknown table, key or verdict is an error naming the line.
func Parse(text string) (*File, error) {
	tables, err := figdesc.ReadTables(text)
	if err != nil {
		return nil, err
	}
	file := &File{Figures: map[string]*Verdict{}, Captions: map[string]*Verdict{}}
	for _, table := range tables {
		if err := file.read(table); err != nil {
			return nil, err
		}
	}
	return file, nil
}

func (f *File) read(table figdesc.Table) error {
	switch {
	case len(table.Path) == 1 && table.Path[0] == "judge":
		if err := known(table, judgeKeys); err != nil {
			return err
		}
		f.Models, f.Tool, f.Judged = table.Values["models"], table.Values["tool"], table.Values["judged"]
		return nil
	case len(table.Path) == 2 && table.Path[0] == "figs":
		return readVerdict(table, figureKeys, f.Figures)
	case len(table.Path) == 2 && table.Path[0] == "captions":
		return readVerdict(table, captionKeys, f.Captions)
	}
	return figdesc.LineError(table.Line, "unknown table; judge.toml has [judge], [figs.NAME] and [captions.KEY]")
}

func readVerdict(table figdesc.Table, keys []string, into map[string]*Verdict) error {
	if err := known(table, keys); err != nil {
		return err
	}
	values := table.Values
	verdict := &Verdict{Key: table.Path[1], SHA256: values["sha256"], TextSHA256: values["text_sha256"], Verdict: values["verdict"], Judges: values["judges"],
		Reason: values["reason"], Author: values["author"], AuthorText: values["author_caption"], AuthorDate: values["author_date"],
		Proposed: map[string]string{}}
	for _, key := range table.Keys {
		if field, ok := strings.CutPrefix(key, "proposed_"); ok {
			verdict.Proposed[field] = values[key]
		}
	}
	if !slices.Contains(verdicts, verdict.Verdict) {
		return figdesc.LineError(table.Line, "verdict is accept, revise or escalate")
	}
	if !slices.Contains(answers, verdict.Author) {
		return figdesc.LineError(table.Line, "author is accept, reject or edit")
	}
	into[verdict.Key] = verdict
	return nil
}

func known(table figdesc.Table, keys []string) error {
	for _, key := range table.Keys {
		if !slices.Contains(keys, key) {
			return figdesc.LineError(table.Line, "unknown key "+figdesc.TOMLString(key)+"; this table takes "+strings.Join(keys, ", "))
		}
	}
	return nil
}

// Verdict is the verdict on caption or figure key, or nil.
func (f *File) Verdict(caption bool, key string) *Verdict {
	if f == nil {
		return nil
	}
	if caption {
		return f.Captions[key]
	}
	return f.Figures[key]
}

// Bytes is the file's text, tables in a stable order: [judge], the figures and the captions by key.
func (f *File) Bytes() []byte {
	lines := []string{"# AI review verdicts (decision 202): written by the judge round, read by relatex review.",
		"# No check reads this file; a verdict holds only for the figure, draft or caption whose sha256 it names.", "",
		figdesc.TOMLHeader("judge")}
	lines = appendSettings(lines, [][2]string{{"models", f.Models}, {"tool", f.Tool}, {"judged", f.Judged}})
	lines = appendVerdicts(lines, "figs", f.Figures, func(v *Verdict) [][2]string {
		return slices.Concat([][2]string{{"sha256", v.SHA256}, {"text_sha256", v.TextSHA256}, {"verdict", v.Verdict}, {"judges", v.Judges}, {"reason", v.Reason}},
			proposals(v, "alt", "long", "details", "level"), [][2]string{{"author", v.Author}, {"author_date", v.AuthorDate}})
	})
	lines = appendVerdicts(lines, "captions", f.Captions, func(v *Verdict) [][2]string {
		return slices.Concat([][2]string{{"sha256", v.SHA256}, {"verdict", v.Verdict}, {"judges", v.Judges}, {"reason", v.Reason}}, proposals(v, "caption"),
			[][2]string{{"author", v.Author}, {"author_caption", v.AuthorText}, {"author_date", v.AuthorDate}})
	})
	return []byte(strings.Join(lines, "\n") + "\n")
}

func proposals(v *Verdict, fields ...string) [][2]string {
	pairs := [][2]string{}
	for _, field := range fields {
		pairs = append(pairs, [2]string{"proposed_" + field, v.Proposed[field]})
	}
	return pairs
}

func appendVerdicts(lines []string, table string, verdicts map[string]*Verdict, settings func(*Verdict) [][2]string) []string {
	keys := make([]string, 0, len(verdicts))
	for key := range verdicts {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, key := range keys {
		lines = append(lines, "", figdesc.TOMLHeader(table, key))
		lines = appendSettings(lines, settings(verdicts[key]))
	}
	return lines
}

func appendSettings(lines []string, pairs [][2]string) []string {
	for _, pair := range pairs {
		if pair[1] != "" {
			lines = append(lines, pair[0]+" = "+figdesc.TOMLString(pair[1]))
		}
	}
	return lines
}

// Write saves the file in one step (a temporary file renamed over it).
func (f *File) Write() error {
	return authordir.WriteFile(f.Path, ".relatex-judge-*.toml", f.Bytes())
}
