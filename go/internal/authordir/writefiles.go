package authordir

import (
	"errors"
	"fmt"
	"os"
)

// File is one file to save: its path, the pattern of its temporary file and its content. Base is the
// content Data was made from, "" for no file; nil saves without a check.
type File struct {
	Path, Pattern string
	Data          []byte
	Base          *string
}

// WriteFiles saves files that belong together: each in one step (WriteFile), and when one fails the
// ones already written get their earlier content back, so half of a decision is never kept. When a file
// changed since its Base was read, none is written.
func WriteFiles(files []File) error {
	for _, file := range files {
		if err := file.unchanged(); err != nil {
			return err
		}
	}
	restores := []func() error{}
	for _, file := range files {
		restore, err := restorer(file)
		if err == nil {
			err = WriteFile(file.Path, file.Pattern, file.Data)
		}
		if err != nil {
			for _, undo := range restores {
				err = errors.Join(err, undo())
			}
			return err
		}
		restores = append(restores, restore)
	}
	return nil
}

// unchanged refuses to save an edit of content the file no longer has.
func (f File) unchanged() error {
	if f.Base == nil {
		return nil
	}
	now, err := os.ReadFile(f.Path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if string(now) != *f.Base {
		return fmt.Errorf("%s was changed by someone else in the meantime. Nothing was saved. Run the command again", f.Path)
	}
	return nil
}

// restorer remembers a file's present content and puts it back when called.
func restorer(file File) (func() error, error) {
	before, err := os.ReadFile(file.Path)
	if errors.Is(err, os.ErrNotExist) {
		return func() error {
			created, linkErr := linkTarget(file.Path) // a link to a file that was not there stays
			if linkErr != nil {
				return linkErr
			}
			return os.Remove(created)
		}, nil
	}
	if err != nil {
		return nil, err
	}
	return func() error { return WriteFile(file.Path, file.Pattern, before) }, nil
}
