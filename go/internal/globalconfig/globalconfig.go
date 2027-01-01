// Package globalconfig finds and reads relatex's global configuration file for the packages below
// the command line (internal/cli checks it and explains its settings).
package globalconfig

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/sarielhp/relatex/internal/fspath"
)

// Path is the global configuration file, $XDG_CONFIG_HOME/relatex/config.jsonc.
func Path() string {
	base := os.Getenv("XDG_CONFIG_HOME")
	if _, set := os.LookupEnv("XDG_CONFIG_HOME"); !set {
		base = defaultConfigBase()
	}
	return filepath.Join(ExpandPath(base), "relatex", "config.jsonc")
}

// defaultConfigBase is the user's configuration directory: ~/.config on Unix, %APPDATA% on
// Windows (decision 129).
func defaultConfigBase() string {
	if runtime.GOOS == "windows" {
		if base, err := os.UserConfigDir(); err == nil {
			return base
		}
	}
	return "~/.config"
}

// ExpandPath is File.expand_path: ~ is the home directory, relative paths are under the
// working directory.
func ExpandPath(path string) string {
	path = fspath.ExpandHome(path)
	absolute, err := filepath.Abs(path)
	if err != nil {
		return path
	}
	return absolute
}

// StripComments is JSONC to JSON in one pass that tracks strings,
// a comma held until the next significant character shows it was trailing.
func StripComments(content string) string {
	var out strings.Builder
	inString, escaped, pendingComma := false, false, false
	characters := []rune(content)
	for index := 0; index < len(characters); {
		character := characters[index]
		if inString {
			out.WriteRune(character)
			switch {
			case escaped:
				escaped = false
			case character == '\\':
				escaped = true
			case character == '"':
				inString = false
			}
			index++
			continue
		}
		if skip := CommentEnd(characters, index); skip >= 0 {
			index = skip
			continue
		}
		if pendingComma && !Whitespace(character) {
			if character != '}' && character != ']' {
				out.WriteByte(',')
			}
			pendingComma = false
		}
		if character == ',' {
			pendingComma = true
		} else {
			inString = character == '"'
			out.WriteRune(character)
		}
		index++
	}
	if pendingComma {
		out.WriteByte(',')
	}
	return out.String()
}

// Whitespace is whether a character separates JSON tokens.
func Whitespace(character rune) bool { return strings.ContainsRune(" \t\n\v\f\r", character) }

// CommentEnd is where a comment starting at index ends, or -1.
func CommentEnd(characters []rune, index int) int {
	if index+1 >= len(characters) || characters[index] != '/' {
		return -1
	}
	switch characters[index+1] {
	case '/':
		for end := index; end < len(characters); end++ {
			if characters[end] == '\n' {
				return end
			}
		}
		return len(characters)
	case '*':
		for end := index + 2; end+1 < len(characters); end++ {
			if characters[end] == '*' && characters[end+1] == '/' {
				return end + 2
			}
		}
		return len(characters)
	}
	return -1
}
