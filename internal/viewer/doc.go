// Package viewer is the document, line wrapping, cursor and scrolling (VIEW-03…08).
// Styled drawing lives in package app; this package is geometry only.
package viewer

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"strings"
	"time"

	"rv/internal/sanitize"
)

// Kind is what the viewer shows.
type Kind int

const (
	Text      Kind = iota
	Binary         // a zero byte in the first 8 KB (VIEW-05)
	TooLarge       // larger than open_max_mb
	Missing        // the file is not on disk (VIEW-08)
	Directory      // a submodule or a folder
	Failed         // cannot be read
)

// Limits are the thresholds from the config.
type Limits struct {
	HighlightMaxKB int
	OpenMaxMB      int
}

// Doc is a loaded file.
type Doc struct {
	Path        string // absolute path
	Kind        Kind
	Size        int64
	ModTime     time.Time
	Lines       []string // cleaned lines without trailing \n and \r; tabs kept
	NoHighlight bool     // larger than highlight_max_kb (VIEW-05)
	Err         error
}

const binaryProbe = 8 << 10

// Load reads a file (VIEW-05, VIEW-06).
func Load(path string, lim Limits) *Doc {
	d := &Doc{Path: path}
	fi, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		d.Kind = Missing
		return d
	case err != nil:
		d.Kind, d.Err = Failed, err
		return d
	case fi.IsDir():
		d.Kind = Directory
		return d
	}
	d.Size, d.ModTime = fi.Size(), fi.ModTime()
	if lim.OpenMaxMB > 0 && d.Size > int64(lim.OpenMaxMB)<<20 {
		d.Kind = TooLarge
		return d
	}
	data, err := os.ReadFile(path)
	if err != nil {
		d.Kind, d.Err = Failed, err
		if errors.Is(err, fs.ErrNotExist) {
			d.Kind = Missing
		}
		return d
	}
	probe := data
	if len(probe) > binaryProbe {
		probe = probe[:binaryProbe]
	}
	if bytes.IndexByte(probe, 0) >= 0 {
		d.Kind = Binary
		return d
	}
	d.NoHighlight = lim.HighlightMaxKB > 0 && d.Size > int64(lim.HighlightMaxKB)<<10
	d.Lines = SplitLines(data)
	return d
}

// SplitLines splits text into lines: the BOM is removed, CRLF is shown without
// \r, control characters and invalid UTF-8 are replaced (SEC-01, VIEW-06).
func SplitLines(data []byte) []string {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if len(data) == 0 {
		return nil
	}
	s := string(data)
	s = strings.TrimSuffix(s, "\n")
	raw := strings.Split(s, "\n")
	for i, l := range raw {
		raw[i] = sanitize.String(strings.TrimSuffix(l, "\r"))
	}
	return raw
}

// Text returns the document text for highlighting.
func (d *Doc) Text() string {
	return strings.Join(d.Lines, "\n") + "\n"
}
