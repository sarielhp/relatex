package cli

import (
	"cmp"
	"crypto/rand"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/fspath"
)

// TerminalReport: how a failure reads in the terminal. The long work directories it names
// are replaced by short links, ~/.cache/relatex/err/<name>, and the message is coloured when
// stderr is a terminal (and NO_COLOR is unset): only the level word, as a compiler writes it,
// the source location bold, the evidence dim. A file name too long to read inside a sentence
// is put on a line of its own. Only the newest links are kept.

const (
	keptLinks = 50
	longPath  = 40
	levelWord = "error"
	// pathWordish is what a path cannot follow: the tail of a home-shortened link (~/.cache).
	pathWordish = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_~"
)

var pathPattern = regexp.MustCompile(pathExpression())

// pathExpression finds absolute paths in a message: from "/" on Unix; on Windows also from a
// drive ("C:\Users\...").
func pathExpression() string {
	if runtime.GOOS == "windows" {
		return `(?:[A-Za-z]:\\|/)[^\t\n\v\f\r :;,'"]+`
	}
	return `/[^\t\n\v\f\r :;,'"]+`
}

// minTerminalWidth is the narrowest width a terminal or COLUMNS may wrap to.
const minTerminalWidth = 40

var levelColours = map[string]string{"fatal": "1;31", "error": "31", "alert": "33", "warning": "36"}

// terminalWidth is how many columns out wraps to: a valid COLUMNS wins, else the terminal's own
// width when out is a terminal, else 0 (a pipe, a file or a test buffer keeps its lines whole).
func terminalWidth(out any) int {
	if columns := strings.TrimSpace(os.Getenv("COLUMNS")); columns != "" {
		if width, err := strconv.Atoi(columns); err == nil && width > 0 {
			return max(width, minTerminalWidth)
		}
	}
	file, ok := out.(*os.File)
	if !ok || file == nil || !isTerminal(file) {
		return 0
	}
	width := terminalColumns(file)
	if width <= 0 {
		return 0
	}
	return max(width, minTerminalWidth)
}

// colourfulOut is colourful for a writer of any type: only a terminal gets ANSI codes.
func colourfulOut(out any) bool {
	file, ok := out.(*os.File)
	return ok && colourful(file)
}

var levelPattern = regexp.MustCompile(`: (fatal|error|alert|warning)\[`)

// colourful is io.tty? && !ENV.key?('NO_COLOR') for a file.
func colourful(file *os.File) bool {
	if _, set := os.LookupEnv("NO_COLOR"); set || file == nil {
		return false
	}
	return isTerminal(file)
}

func paint(text, code string, colour bool) string {
	if !colour {
		return text
	}
	return "\x1b[" + code + "m" + text + "\x1b[0m"
}

// failureText is TerminalReport.failure: `relatex: error: <message>`, its level word the only
// red, wrapped to the first width when one is given.
func failureText(message string, colour bool, widths ...int) string {
	width := firstWidth(widths)
	lines := messageLines(shorten(message))
	head := ""
	if len(lines) > 0 {
		head = lines[0]
	}
	headPrefix := "relatex: " + paint(levelWord, levelColours[levelWord], colour) + ": "
	result := []string{wrapIndented(headPrefix, head, width)}
	for _, line := range lines[1:] {
		switch {
		case strings.HasPrefix(line, "Evidence:"):
			line = paint(wrapText(line, width), "2", colour)
		case strings.HasPrefix(line, "  at "):
			line = paint(wrapText(line, width), "1", colour)
		default:
			line = wrapText(line, width)
		}
		result = append(result, line)
	}
	return strings.Join(result, "\n")
}

// firstWidth is an optional wrapping width: 0 when a caller gives none.
func firstWidth(widths []int) int {
	if len(widths) > 0 {
		return widths[0]
	}
	return 0
}

// messageLines is TerminalReport.lines: the message's lines, a long file name moved onto a
// line of its own.
func messageLines(message string) []string {
	raw := strings.Split(message, "\n")
	if strings.HasSuffix(message, "\n") {
		raw = raw[:len(raw)-1]
	}
	lines := []string{}
	for _, line := range raw {
		lines = append(lines, breakLongNames(line)...)
	}
	return lines
}

// breakLongNames is the file-name half of TerminalReport.lines.
func breakLongNames(line string) []string {
	if line == "" {
		return []string{""}
	}
	lines := []string{}
	last := 0
	for _, match := range pathMatches(line) {
		begin, end := match[0], match[1]
		path := line[begin:end]
		if !ownLine(path) {
			continue
		}
		lines = append(lines, strings.TrimRight(line[last:begin], " \t"))
		last = begin
	}
	lines = append(lines, strings.TrimRight(line[last:], " \t"))
	if len(lines) > 1 && lines[0] == "" {
		lines = lines[1:]
	}
	for index := 1; index < len(lines); index++ {
		lines[index] = "  " + lines[index]
	}
	return lines
}

// ownLine: a name too long to read inside a sentence, and not already a short link.
func ownLine(path string) bool {
	if len(path) <= longPath {
		return false
	}
	info, err := os.Stat(path)
	return err != nil || !info.IsDir()
}

// pathMatches is pathPattern's matches that begin a path: not the tail of a home-shortened
// link, whose leading ~ is not part of the pattern, and not a URL's "//host/..." after its
// scheme (books/0003's "http://cs.uiuc.edu/..." was broken onto a line of its own).
func pathMatches(line string) [][]int {
	matches := [][]int{}
	for _, match := range pathPattern.FindAllStringIndex(line, -1) {
		begin := match[0]
		if begin > 0 && strings.ContainsRune(pathWordish, rune(line[begin-1])) {
			continue
		}
		if begin > 0 && line[begin-1] == ':' && strings.HasPrefix(line[begin:], "//") {
			continue
		}
		matches = append(matches, match)
	}
	return matches
}

// diagnosticsText is TerminalReport.diagnostics: one per line, the level coloured, wrapped to
// the first width when one is given.
func diagnosticsText(lines []string, colour bool, widths ...int) string {
	width := firstWidth(widths)
	painted := make([]string, len(lines))
	for index, line := range lines {
		painted[index] = wrapText(levelPattern.ReplaceAllStringFunc(line, func(match string) string {
			level := levelPattern.FindStringSubmatch(match)[1]
			return ": " + paint(level, levelColours[level], colour) + "["
		}), width)
	}
	return strings.Join(painted, "\n")
}

// shorten: relatex's own work directories named in the message, when long, become short links to them; a file in
// one keeps its name after the same link; a path under the home directory starts with ~. A directory of the author's
// is named as it is: nobody knows it by a link.
func shorten(message string) string {
	links := map[string]string{}
	var builder strings.Builder
	last := 0
	for _, match := range pathMatches(message) {
		path := message[match[0]:match[1]]
		replacement := shortPath(links, path)
		if replacement == path {
			continue
		}
		builder.WriteString(message[last:match[0]])
		builder.WriteString(replacement)
		last = match[1]
	}
	if last == 0 {
		return message
	}
	builder.WriteString(message[last:])
	return builder.String()
}

// ownDirectory is whether a path is in relatex's cache or in the projects directory.
func ownDirectory(path string) bool {
	return within(path, []string{command.CacheRoot(), cmp.Or(os.Getenv("RELATEX_PROJECTS_DIR"), command.CacheRoot())})
}

// shortPath is one path as a person reads it: under ~, or a long directory's short link, a file
// under that link.
func shortPath(links map[string]string, path string) string {
	short := homeShorten(path)
	if len(short) <= longPath || !ownDirectory(path) {
		return short
	}
	info, err := os.Stat(path)
	if err != nil {
		return short
	}
	if info.IsDir() {
		return linkOnce(links, path)
	}
	parent := filepath.Dir(path)
	if len(homeShorten(parent)) <= longPath {
		return short
	}
	if parentInfo, err := os.Stat(parent); err != nil || !parentInfo.IsDir() {
		return short
	}
	return filepath.Join(linkOnce(links, parent), filepath.Base(path))
}

// linkOnce links a directory once per message, so a work directory and a file inside it show
// the same short link.
func linkOnce(links map[string]string, path string) string {
	if target, ok := links[path]; ok {
		return target
	}
	target := link(path)
	links[path] = target
	return target
}

// homeShorten replaces the home directory's prefix with ~.
func homeShorten(path string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return path
	}
	if path == home {
		return "~"
	}
	if strings.HasPrefix(path, home+string(filepath.Separator)) {
		return "~" + path[len(home):]
	}
	return path
}

func link(path string) string {
	root := filepath.Join(command.CacheRoot(), "err")
	if err := os.MkdirAll(root, 0o755); err != nil {
		return path
	}
	target := filepath.Join(root, randomName())
	if err := os.Symlink(path, target); err != nil {
		return path
	}
	prune(root)
	home, err := os.UserHomeDir()
	if err == nil && fspath.Inside(home, target) {
		return "~" + target[len(home):]
	}
	return target
}

// randomName is SecureRandom.alphanumeric(6).downcase.
func randomName() string {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
	bytes := make([]byte, 6)
	if _, err := rand.Read(bytes); err != nil {
		return "link00"
	}
	for index, value := range bytes {
		bytes[index] = alphabet[int(value)%len(alphabet)]
	}
	return strings.ToLower(string(bytes))
}

func prune(root string) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	type entry struct {
		path    string
		modTime int64
	}
	links := []entry{}
	for _, item := range entries {
		path := filepath.Join(root, item.Name())
		info, err := os.Lstat(path)
		if err == nil && info.Mode()&os.ModeSymlink != 0 {
			links = append(links, entry{path, info.ModTime().UnixNano()})
		}
	}
	sort.SliceStable(links, func(a, b int) bool { return links[a].modTime > links[b].modTime })
	for index, item := range links {
		if index >= keptLinks {
			_ = os.Remove(item.path)
		}
	}
}
