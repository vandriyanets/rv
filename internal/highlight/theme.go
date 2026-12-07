package highlight

import (
	"image/color"

	"charm.land/lipgloss/v2"
)

// Theme holds the UI colors and the highlight class colors.
type Theme struct {
	Name string

	Text         color.Color
	Dim          color.Color // hints, secondary text
	LineNr       color.Color
	CursorLineBg color.Color // cursor line in a file (VIEW-02)
	SelectionBg  color.Color // tree cursor, selection in a list
	BarBg        color.Color // top and bottom bars
	Border       color.Color
	Accent       color.Color // project name, keys in hints
	Warning      color.Color // detached HEAD, filter
	Error        color.Color
	OpenFile     color.Color // open file in the tree (TREE-06)
	Dir          color.Color

	Classes [numClasses]color.Color
	Italic  [numClasses]bool
	Bold    [numClasses]bool
}

func c(s string) color.Color { return lipgloss.Color(s) }

// Dark is the dark theme.
var Dark = func() Theme {
	t := Theme{
		Name:         "dark",
		Text:         c("#d0d3d8"),
		Dim:          c("#7b8494"),
		LineNr:       c("#596273"),
		CursorLineBg: c("#2a2f38"),
		SelectionBg:  c("#36404f"),
		BarBg:        c("#1f232a"),
		Border:       c("#3a4250"),
		Accent:       c("#6fb3f2"),
		Warning:      c("#e6c06e"),
		Error:        c("#ee7272"),
		OpenFile:     c("#8fd18a"),
		Dir:          c("#8ab4e8"),
	}
	t.Classes = [numClasses]color.Color{
		Plain:       t.Text,
		Keyword:     c("#cf8ee8"),
		Type:        c("#e6c06e"),
		String:      c("#9ccc7e"),
		Number:      c("#e09a62"),
		Constant:    c("#e09a62"),
		Comment:     c("#7b8494"),
		Preproc:     c("#cf8ee8"),
		Function:    c("#6fb3f2"),
		Builtin:     c("#5fc4cf"),
		Tag:         c("#ee7c86"),
		Attribute:   c("#e09a62"),
		Operator:    c("#b6bcc6"),
		Punctuation: c("#b6bcc6"),
		Inserted:    c("#9ccc7e"),
		Deleted:     c("#ee7c86"),
		Heading:     c("#6fb3f2"),
	}
	t.Italic[Comment] = true
	t.Bold[Heading] = true
	return t
}()

// Light is the light theme.
var Light = func() Theme {
	t := Theme{
		Name:         "light",
		Text:         c("#24292f"),
		Dim:          c("#6e7781"),
		LineNr:       c("#9aa3ad"),
		CursorLineBg: c("#eef1f5"),
		SelectionBg:  c("#d5e3f5"),
		BarBg:        c("#e8ebef"),
		Border:       c("#c9d1d9"),
		Accent:       c("#1f6feb"),
		Warning:      c("#9a6700"),
		Error:        c("#cf222e"),
		OpenFile:     c("#1a7f37"),
		Dir:          c("#0b58c4"),
	}
	t.Classes = [numClasses]color.Color{
		Plain:       t.Text,
		Keyword:     c("#a0309e"),
		Type:        c("#9a6700"),
		String:      c("#2f7d32"),
		Number:      c("#b35900"),
		Constant:    c("#b35900"),
		Comment:     c("#7d8590"),
		Preproc:     c("#a0309e"),
		Function:    c("#1f5fd1"),
		Builtin:     c("#0a7a8f"),
		Tag:         c("#c4314b"),
		Attribute:   c("#b35900"),
		Operator:    c("#4f5862"),
		Punctuation: c("#4f5862"),
		Inserted:    c("#1a7f37"),
		Deleted:     c("#cf222e"),
		Heading:     c("#1f5fd1"),
	}
	t.Italic[Comment] = true
	t.Bold[Heading] = true
	return t
}()

// ByName returns the theme for a config name.
func ByName(name string) Theme {
	if name == "light" {
		return Light
	}
	return Dark
}

// Style is the style of a class.
func (t Theme) Style(cl Class) lipgloss.Style {
	s := lipgloss.NewStyle().Foreground(t.Classes[cl])
	if t.Italic[cl] {
		s = s.Italic(true)
	}
	if t.Bold[cl] {
		s = s.Bold(true)
	}
	return s
}
