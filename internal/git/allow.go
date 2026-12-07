package git

import (
	"fmt"
	"strings"
)

type kind int

const (
	kindRead   kind = iota // read only, has a timeout
	kindChange             // changes the working tree, never interrupted
)

// NotAllowedError means the command is not in the allowlist (spec section 6).
type NotAllowedError struct {
	Args   []string
	Reason string
}

func (e *NotAllowedError) Error() string {
	return fmt.Sprintf("git %s is not allowed in rv: %s", strings.Join(e.Args, " "), e.Reason)
}

// readCommands are the commands that read state.
var readCommands = map[string]bool{
	"status": true, "rev-parse": true, "log": true, "ls-files": true,
	"for-each-ref": true, "show": true, "diff": true, "merge-base": true,
	"rev-list": true,
}

// forbiddenFlags are forbidden in any command.
var forbiddenFlags = map[string]bool{
	"--force": true, "-f": true, "--discard-changes": true, "--merge": true,
	"-m": true, "--orphan": true, "-c": true, "-C": true, "--create": true,
	"--force-create": true, "--hard": true, "--exec": true, "--upload-pack": true,
	"--output": true, "--ignore-other-worktrees": true,
}

func forbidden(arg string) bool {
	name, _, _ := strings.Cut(arg, "=")
	return forbiddenFlags[name]
}

// positional is an argument that cannot be read as a flag.
func positional(arg string) bool {
	return arg != "" && !strings.HasPrefix(arg, "-")
}

// Check checks the command against the allowlist before it runs.
func Check(args []string) (kind, error) {
	deny := func(reason string) (kind, error) {
		return 0, &NotAllowedError{Args: args, Reason: reason}
	}
	if len(args) == 0 {
		return deny("empty command")
	}
	sub, rest := args[0], args[1:]
	for _, a := range rest {
		if a == "--" {
			break
		}
		if forbidden(a) {
			return deny("flag " + a)
		}
	}
	switch {
	case readCommands[sub]:
		return kindRead, nil
	case sub == "version" && len(rest) == 0:
		return kindRead, nil
	case sub == "remote":
		if len(rest) == 2 && rest[0] == "get-url" && positional(rest[1]) {
			return kindRead, nil
		}
		return deny("only remote get-url <name> is allowed")
	case sub == "switch":
		switch {
		case len(rest) == 1 && positional(rest[0]):
			return kindChange, nil
		case len(rest) == 2 && (rest[0] == "--track" || rest[0] == "--detach") && positional(rest[1]):
			return kindChange, nil
		}
		return deny("only switch <branch>, switch --track <remote branch>, switch --detach <commit> are allowed")
	}
	return deny("command is not in the allowlist")
}
