// Пакет viewer — документ, перенос строк, курсор и прокрутка (VIEW-03…08).
// Отрисовка со стилями — в пакете app; здесь только геометрия.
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

// Kind — что открыто в области просмотра.
type Kind int

const (
	Text      Kind = iota
	Binary         // нулевой байт в первых 8 КБ (VIEW-05)
	TooLarge       // больше open_max_mb
	Missing        // файла нет на диске (VIEW-08)
	Directory      // подмодуль или папка
	Failed         // не прочитать
)

// Limits — пороги из конфига.
type Limits struct {
	HighlightMaxKB int
	OpenMaxMB      int
}

// Doc — загруженный файл.
type Doc struct {
	Path        string // абсолютный путь
	Kind        Kind
	Size        int64
	ModTime     time.Time
	Lines       []string // очищенные строки без \n и \r в конце; табы сохранены
	NoHighlight bool     // больше highlight_max_kb (VIEW-05)
	Err         error
}

const binaryProbe = 8 << 10

// Load читает файл (VIEW-05, VIEW-06).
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

// SplitLines делит текст на строки: BOM убирается, CRLF показывается без
// \r, управляющие символы и неверный UTF-8 заменяются (SEC-01, VIEW-06).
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

// Text возвращает текст документа для подсветки.
func (d *Doc) Text() string {
	return strings.Join(d.Lines, "\n") + "\n"
}
