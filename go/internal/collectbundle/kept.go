package collectbundle

import (
	"archive/tar"
	"os"
	"time"
)

// Kept is what a collection kept for later runs was made from, beside the inputs the recorder names (FLSDeps):
// what a later run compares with the paper and the machine as they are then. A collection written for
// somebody to carry away (collect -o) has none.
type Kept struct {
	// TakenAt is when the paper was looked at, before the collection read it (Unix time in nanoseconds).
	TakenAt int64 `json:"taken_at"`
	// Sources are the files of the paper's snapshot, by their path relative to the paper.
	Sources []FileStamp `json:"sources,omitempty"`
	// Written are the files LaTeX itself wrote, by the path they would have in the paper.
	Written []FileStamp `json:"written,omitempty"`
	// System are the inputs from the TeX installation, by absolute path.
	System []FileStamp `json:"system,omitempty"`
	// Outside identifies the TeX installation, the fonts and what the search folders hold; "" when they
	// could not be identified, and then the collection is not used again.
	Outside string `json:"outside,omitempty"`
	// Lookups are what the paper names below a search folder that is too large to list; nil without one.
	Lookups *Lookups `json:"lookups,omitempty"`
}

// Lookups are folders in the search folders that the files LaTeX read name: a file that comes to
// stand there later is read by the next build, and no recorder names a file that was not there.
type Lookups struct {
	// Paths are the folders below a search folder, each with a slash at its end.
	Paths []string `json:"paths,omitempty"`
	// Found identifies what was there, "" when that could not be said; then the collection is not used again.
	Found string `json:"found,omitempty"`
}

// FileStamp is one file as it was: its digest, and the size and times that tell without reading it that
// it is still the same.
type FileStamp struct {
	Path     string `json:"path"`
	SHA256   string `json:"sha256,omitempty"`
	Size     int64  `json:"size"`
	Modified int64  `json:"modified"`
	Changed  int64  `json:"changed"`
}

// settling is how long before the look at it a file must have been left alone for its times to speak for
// it: two writes within one tick of the file system's clock leave the same time (FAT counts two seconds).
const settling = 2 * time.Second

// StampFile is the file's size and times, without its digest; false when it is no regular file.
func StampFile(name, path string) (FileStamp, bool) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return FileStamp{}, false
	}
	stamp := FileStamp{Path: name, Size: info.Size(), Modified: info.ModTime().UnixNano()}
	if header, err := tar.FileInfoHeader(info, ""); err == nil && !header.ChangeTime.IsZero() {
		stamp.Changed = header.ChangeTime.UnixNano()
	}
	return stamp, true
}

// SameAs is whether the file at path still has the recorded bytes. Size and times decide when they can;
// the digest does when a time differs, was fresh at takenAt, or comes from a file system that keeps none.
func (s FileStamp) SameAs(path string, takenAt int64) bool {
	now, regular := StampFile(s.Path, path)
	if !regular || now.Size != s.Size {
		return false
	}
	settled := takenAt - int64(settling)
	if s.Changed%int64(time.Second) != 0 && s.Modified < settled && s.Changed < settled &&
		now.Modified == s.Modified && now.Changed == s.Changed {
		return true
	}
	sum, _, err := fileSHA256(path)
	return err == nil && s.SHA256 != "" && sum == s.SHA256
}
