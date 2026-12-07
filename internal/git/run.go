// Package git is the only place where rv runs git (GIT-01).
//
// Every command passes the allowlist before it runs (spec section 6).
// Read commands have a timeout; commands that change the working tree are
// never interrupted: an interrupted switch would leave the tree half switched.
package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

// ReadTimeout is the timeout for read commands (GIT-03).
const ReadTimeout = 30 * time.Second

// Runner runs git in the folder Dir.
type Runner struct {
	Dir string
}

// Error means git exited with an error.
type Error struct {
	Args     []string
	ExitCode int
	Stderr   string
	Err      error
}

func (e *Error) Error() string {
	msg := strings.TrimSpace(e.Stderr)
	if msg == "" && e.Err != nil {
		msg = e.Err.Error()
	}
	if i := strings.IndexByte(msg, '\n'); i >= 0 {
		msg = msg[:i]
	}
	return fmt.Sprintf("git %s: %s", e.Args[0], msg)
}

// Message is the full git error text for a window (BR-05).
func (e *Error) Message() string {
	if s := strings.TrimSpace(e.Stderr); s != "" {
		return s
	}
	if e.Err != nil {
		return e.Err.Error()
	}
	return fmt.Sprintf("git %s exited with code %d", e.Args[0], e.ExitCode)
}

// ErrGitNotFound means git is not in PATH.
var ErrGitNotFound = errors.New("git not found in PATH: install git 2.23 or newer")

// Run checks the command against the allowlist and runs it. Read commands
// stop on ctx and after ReadTimeout; changing commands do not.
func (r Runner) Run(ctx context.Context, args ...string) ([]byte, error) {
	k, err := Check(args)
	if err != nil {
		return nil, err
	}
	if k == kindRead {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, ReadTimeout)
		defer cancel()
	} else {
		// A changing command runs to the end even if rv exits.
		ctx = context.Background()
	}
	full := append([]string{"-c", "core.quotepath=off", "-c", "color.ui=false"}, args...)
	cmd := exec.CommandContext(ctx, "git", full...)
	cmd.Dir = r.Dir
	cmd.Env = Environ(os.Environ())
	// Without a controlling terminal, ssh, gpg and credential helpers cannot
	// ask for a password over the UI; stdin is /dev/null.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err = cmd.Run()
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return nil, ErrGitNotFound
		}
		gerr := &Error{Args: args, Stderr: stderr.String(), Err: err, ExitCode: -1}
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			gerr.ExitCode = ee.ExitCode()
		}
		if ctx.Err() == context.DeadlineExceeded {
			gerr.Stderr = fmt.Sprintf("no answer within %s", ReadTimeout)
		}
		return stdout.Bytes(), gerr
	}
	return stdout.Bytes(), nil
}

// Environ returns the environment for git (GIT-02). Variables that would
// point git at another repository are removed.
func Environ(base []string) []string {
	drop := map[string]bool{
		"GIT_DIR": true, "GIT_WORK_TREE": true, "GIT_INDEX_FILE": true,
		"GIT_OBJECT_DIRECTORY": true, "GIT_COMMON_DIR": true, "GIT_PREFIX": true,
		"GIT_TERMINAL_PROMPT": true, "GIT_OPTIONAL_LOCKS": true, "LC_ALL": true,
		"GIT_PAGER": true, "PAGER": true,
	}
	env := make([]string, 0, len(base)+4)
	for _, kv := range base {
		name, _, _ := strings.Cut(kv, "=")
		if !drop[name] {
			env = append(env, kv)
		}
	}
	return append(env,
		"GIT_TERMINAL_PROMPT=0",
		"GIT_OPTIONAL_LOCKS=0",
		"LC_ALL=C",
		"GIT_PAGER=cat",
	)
}
