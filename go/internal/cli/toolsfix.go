package cli

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/sarielhp/relatex/internal/browser"
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/globalconfig"
	"github.com/sarielhp/relatex/internal/ojson"
)

// relatex doctor --fix-tools: a "tools" path that names no program (a moved or removed install) is
// set to the program the default lookup finds instead, in the global configuration itself, with its
// comments kept and a dated copy of the old file beside it. The lookup still never replaces a
// configured program by itself (decision 129): the user asks for the change and sees each one.

// fixToolsFlag is the doctor option.
const fixToolsFlag = "--fix-tools"

// defaultTool is the program a tool's lookup finds with no configured path: the browser's default
// install, else the program on PATH (gs for ghostscript, as command.Locate names it).
func defaultTool(name string) string {
	if name == "browser" {
		if path := browser.DefaultBrowser(); command.IsExecutable(path) {
			return path
		}
		return ""
	}
	if name == "ghostscript" {
		return command.Executable("gs")
	}
	return command.Executable(name)
}

// brokenTool is a configured tool path that names no program, with the default lookup's program
// ("" when there is none).
func brokenTool(name string) (configured, replacement string, broken bool) {
	configured = command.ConfiguredTool(name)
	if configured == "" || command.Executable(configured) != "" {
		return "", "", false
	}
	return configured, defaultTool(name), true
}

// brokenToolNote is doctor's note on a configured path that names no program.
func brokenToolNote(name string) string {
	_, replacement, broken := brokenTool(name)
	if !broken || replacement == "" {
		return "config names no program here"
	}
	return "config names no program here; " + replacement + " is installed: run relatex doctor " + fixToolsFlag +
		" to use it"
}

// fixTools rewrites the global configuration's broken "tools" paths and says what it did, one line
// each. It configures the tools again, so the report that follows shows the new paths.
func fixTools() []string {
	path := globalConfigPath()
	content, err := os.ReadFile(path)
	if err != nil {
		return []string{"no global configuration (" + path + "): nothing to fix"}
	}
	text, lines, edits := []rune(string(content)), []string{}, []runeEdit{}
	spans := toolValueSpans(text)
	for _, name := range command.ToolNames {
		configured, replacement, broken := brokenTool(name)
		span, present := spans[name]
		switch {
		case !broken || !present:
			continue
		case replacement == "":
			lines = append(lines, "tools."+name+": "+configured+" names no program and none is installed; left as it is")
		default:
			edits = append(edits, runeEdit{span, jsonString(replacement)})
			lines = append(lines, "tools."+name+": "+configured+" -> "+replacement)
		}
	}
	if len(lines) == 0 {
		return []string{"every configured tool path names a program: nothing to fix"}
	}
	if len(edits) > 0 {
		lines = append(lines, writeFixedConfig(path, content, applyEdits(text, edits)))
		configureTools()
	}
	return lines
}

// writeFixedConfig keeps the old file as PATH.bak-YYYYMMDD-HHMMSS and writes the new text, after
// checking that it still reads.
func writeFixedConfig(path string, old []byte, text string) string {
	if _, err := ojson.Decode(strings.NewReader(stripComments(text))); err != nil {
		failRuntime("%s: the fixed configuration does not read (%s); nothing was changed", path, jsonMessage(err))
	}
	mode := os.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	backup := path + ".bak-" + time.Now().Format("20060102-150405")
	if err := os.WriteFile(backup, old, mode); err != nil {
		panic(systemCall(err))
	}
	if err := os.WriteFile(path, []byte(text), mode); err != nil {
		panic(systemCall(err))
	}
	return "wrote " + path + " (the old file is " + backup + ")"
}

// jsonString is text as a JSON string.
func jsonString(text string) string {
	data, err := json.Marshal(text)
	if err != nil {
		failRuntime("%v", err)
	}
	return string(data)
}

// runeEdit replaces a span with new text.
type runeEdit struct {
	span runeSpan
	text string
}

// applyEdits replaces each edit's span, the last in the text first, so earlier spans keep their place.
func applyEdits(text []rune, edits []runeEdit) string {
	slices.SortFunc(edits, func(a, b runeEdit) int { return b.span.start - a.span.start })
	for _, edit := range edits {
		text = slices.Concat(text[:edit.span.start], []rune(edit.text), text[edit.span.end:])
	}
	return string(text)
}

// runeSpan is a range [start, end) of runes.
type runeSpan struct{ start, end int }

// jsoncWalk is the state of toolValueSpans: the nesting depth, the depth of the top-level "tools"
// object's members (0 outside it), the last key and whether its value comes next.
type jsoncWalk struct {
	depth, toolsDepth int
	key               string
	value             bool
	spans             map[string]runeSpan
}

// toolValueSpans are, in JSONC text, where each value of the top-level "tools" object stands (a
// string with its quotes, or a literal such as null). Comments and strings are skipped as
// stripComments skips them.
func toolValueSpans(text []rune) map[string]runeSpan {
	walk := jsoncWalk{spans: map[string]runeSpan{}}
	for index := 0; index < len(text); {
		if skip := globalconfig.CommentEnd(text, index); skip >= 0 {
			index = skip
			continue
		}
		index = walk.step(text, index)
	}
	return walk.spans
}

// step reads the token at index and returns the index after it.
func (w *jsoncWalk) step(text []rune, index int) int {
	switch character := text[index]; {
	case character == '"':
		end := jsoncStringEnd(text, index)
		w.token(string(text[index+1:max(index+1, end-1)]), runeSpan{index, end})
		return end
	case character == ':':
		w.value = true
	case character == '{' || character == '[':
		if character == '{' && w.value && w.depth == 1 && w.key == "tools" {
			w.toolsDepth = 2
		}
		w.depth, w.value = w.depth+1, false
	case character == '}' || character == ']':
		w.depth, w.value = w.depth-1, false
		if w.depth < w.toolsDepth {
			w.toolsDepth = -1
		}
	case character == ',':
		w.value = false
	case !globalconfig.Whitespace(character):
		end := index
		for end < len(text) && strings.ContainsRune("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789.+-", text[end]) {
			end++
		}
		end = max(end, index+1)
		w.token("", runeSpan{index, end})
		return end
	}
	return index + 1
}

// token is a string or literal: a key, or a value recorded when it is a member of "tools".
func (w *jsoncWalk) token(content string, span runeSpan) {
	if !w.value {
		w.key = content
		return
	}
	if w.depth == w.toolsDepth {
		w.spans[w.key] = span
	}
	w.value = false
}

// jsoncStringEnd is the index after the string that opens at index.
func jsoncStringEnd(text []rune, index int) int {
	for end := index + 1; end < len(text); end++ {
		switch text[end] {
		case '\\':
			end++
		case '"':
			return end + 1
		}
	}
	return len(text)
}
