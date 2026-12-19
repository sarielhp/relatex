package core

import "github.com/sarielhp/relatex/internal/figures"

// Assets is the image bookkeeping of a render (decision 204): the file each image (asset and placement) was written
// to, the figure names claimed so far, and the prefix a chapter file reads them through (one directory down).
type Assets struct {
	written map[string]string
	names   *figures.Names
	prefix  string
}

// Reset starts a render: no image written yet (the figure names stay claimed).
func (a *Assets) Reset() { a.written = map[string]string{} }

// Written is the file the image key was written to, and whether it was.
func (a *Assets) Written(key string) (string, bool) {
	name, ok := a.written[key]
	return name, ok
}

// Record notes the file the image key was written to.
func (a *Assets) Record(key, name string) { a.written[key] = name }

// Names is the figure names claimed so far, nil before the first image; SetNames installs them.
func (a *Assets) Names() *figures.Names { return a.names }

// SetNames installs the figure names.
func (a *Assets) SetNames(names *figures.Names) { a.names = names }

// Prefix is the path prefix of image files as the file being written reads them; SetPrefix sets it.
func (a *Assets) Prefix() string { return a.prefix }

// SetPrefix sets the path prefix of image files.
func (a *Assets) SetPrefix(prefix string) { a.prefix = prefix }
