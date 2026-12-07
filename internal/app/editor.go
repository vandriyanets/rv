package app

import (
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"syscall"

	tea "charm.land/bubbletea/v2"

	"rv/internal/sanitize"
)

// SplitArgs splits the editor template into arguments before substitution (SEC-02):
// spaces separate, single and double quotes group, \ escapes the next character
// outside single quotes.
func SplitArgs(s string) ([]string, error) {
	var args []string
	var cur strings.Builder
	inArg, quote := false, rune(0)
	escaped := false
	for _, r := range s {
		switch {
		case escaped:
			cur.WriteRune(r)
			escaped = false
		case r == '\\' && quote != '\'':
			escaped, inArg = true, true
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '\'' || r == '"':
			quote, inArg = r, true
		case r == ' ' || r == '\t':
			if inArg {
				args = append(args, cur.String())
				cur.Reset()
				inArg = false
			}
		default:
			cur.WriteRune(r)
			inArg = true
		}
	}
	if quote != 0 || escaped {
		return nil, errors.New("unclosed quote in the editor template")
	}
	if inArg {
		args = append(args, cur.String())
	}
	if len(args) == 0 {
		return nil, errors.New("empty editor template")
	}
	return args, nil
}

// EditorArgs substitutes {file}, {line}, {col} in the template arguments. If
// the template has no {file}, the path is added as the last argument (VIEW-09).
func EditorArgs(template, file string, line, col int) ([]string, error) {
	args, err := SplitArgs(template)
	if err != nil {
		return nil, err
	}
	r := strings.NewReplacer("{file}", file, "{line}", strconv.Itoa(line), "{col}", strconv.Itoa(col))
	hasFile := false
	for i, a := range args {
		if strings.Contains(a, "{file}") {
			hasFile = true
		}
		args[i] = r.Replace(a)
	}
	if !hasFile {
		args = append(args, file)
	}
	return args, nil
}

// openInEditor opens the file at the cursor line; rv stays open.
func (m *Model) openInEditor() tea.Cmd {
	file, line := m.openAbs, 1
	if m.view != nil {
		line = m.view.Cursor() + 1
	}
	if m.focus == focusTree && m.sidebar {
		if r, ok := m.tree.Current(); ok && r.IsFile() {
			p := m.projects[r.Project]
			if r.Project != m.openProj || r.Node.Path != m.openRel {
				file, line = p.dir+"/"+r.Node.Path, 1
			}
		}
	}
	if file == "" {
		return m.setStatus("No file is open", statusWarn)
	}
	args, err := EditorArgs(m.cfg.Editor, file, line, 1)
	if err != nil {
		return m.setStatus(err.Error(), statusError)
	}
	name := sanitize.OneLine(file)
	if i := strings.LastIndexByte(name, '/'); i >= 0 {
		name = name[i+1:]
	}
	status := m.setStatus(fmt.Sprintf("Opening in editor: %s:%d", name, line), statusInfo)
	return tea.Batch(status, func() tea.Msg {
		return editorMsg{err: startDetached(args), prog: args[0]}
	})
}

// startDetached starts a program without a shell and without a terminal: the
// editor output does not reach the rv screen.
func startDetached(args []string) error {
	cmd := exec.Command(args[0], args[1:]...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait() //nolint:errcheck // the editor exit code does not matter
	return nil
}

func editorError(prog string, err error) string {
	if errors.Is(err, exec.ErrNotFound) {
		if prog == "code" {
			// ENV-04
			return "Command code not found: install VS Code and the WSL extension on Windows " +
				"and check that Windows paths are in the WSL PATH (appendWindowsPath)"
		}
		return "Editor not found: " + sanitize.OneLine(prog) + "; set editor in the config"
	}
	return "Editor failed to start: " + sanitize.OneLine(err.Error())
}
