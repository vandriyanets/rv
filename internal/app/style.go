package app

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"

	"rv/internal/highlight"
)

// glyphs are the UI symbols (ENV-06): box drawing and ▸ ▾ ● … ↪ ↑ ↓ ← → only,
// or their ASCII replacements.
type glyphs struct {
	closed, open, current, ellipsis, wrap, sep string
	ascii                                      bool
	border                                     lipgloss.Border
}

func newGlyphs(mode string) glyphs {
	if mode == "ascii" {
		return glyphs{closed: ">", open: "v", current: "*", ellipsis: "...", wrap: "->", sep: "|",
			ascii: true, border: lipgloss.ASCIIBorder()}
	}
	return glyphs{closed: "▸", open: "▾", current: "●", ellipsis: "…", wrap: "↪", sep: "│",
		border: lipgloss.RoundedBorder()}
}

// ColorProfile picks the number of colors (ENV-05): COLORTERM=truecolor/24bit or
// WT_SESSION (Windows Terminal) means 24-bit, otherwise 256. The color setting
// in the config overrides the choice.
func ColorProfile(setting string, getenv func(string) string) colorprofile.Profile {
	switch setting {
	case "truecolor":
		return colorprofile.TrueColor
	case "256":
		return colorprofile.ANSI256
	}
	ct := strings.ToLower(getenv("COLORTERM"))
	if ct == "truecolor" || ct == "24bit" || getenv("WT_SESSION") != "" {
		return colorprofile.TrueColor
	}
	return colorprofile.ANSI256
}

// styles are the styles built from the theme.
type styles struct {
	theme highlight.Theme

	bar, barDim, barAccent, barWarn, barErr lipgloss.Style
	text, dim, lineNr, dir, openFile        lipgloss.Style
	selection, selectionDim, cursorLine     lipgloss.Style
	sep, warn, err, accent, key             lipgloss.Style
	modal, modalTitle                       lipgloss.Style
	classes                                 []lipgloss.Style
	classesOnCursor                         []lipgloss.Style
}

func newStyles(t highlight.Theme, g glyphs) styles {
	n := lipgloss.NewStyle
	s := styles{theme: t}
	s.bar = n().Foreground(t.Text).Background(t.BarBg)
	s.barDim = n().Foreground(t.Dim).Background(t.BarBg)
	s.barAccent = n().Foreground(t.Accent).Background(t.BarBg).Bold(true)
	s.barWarn = n().Foreground(t.Warning).Background(t.BarBg).Bold(true)
	s.barErr = n().Foreground(t.Error).Background(t.BarBg).Bold(true)
	s.text = n().Foreground(t.Text)
	s.dim = n().Foreground(t.Dim)
	s.lineNr = n().Foreground(t.LineNr)
	s.dir = n().Foreground(t.Dir)
	s.openFile = n().Foreground(t.OpenFile).Bold(true)
	s.selection = n().Background(t.SelectionBg)
	s.selectionDim = n().Background(t.CursorLineBg)
	s.cursorLine = n().Background(t.CursorLineBg)
	s.sep = n().Foreground(t.Border)
	s.warn = n().Foreground(t.Warning)
	s.err = n().Foreground(t.Error)
	s.accent = n().Foreground(t.Accent)
	s.key = n().Foreground(t.Accent).Bold(true)
	s.modal = n().Border(g.border).BorderForeground(t.Border).Padding(0, 1)
	s.modalTitle = n().Foreground(t.Accent).Bold(true)
	for cl := highlight.Plain; cl <= highlight.Heading; cl++ {
		st := t.Style(cl)
		s.classes = append(s.classes, st)
		s.classesOnCursor = append(s.classesOnCursor, st.Background(t.CursorLineBg))
	}
	return s
}
