// Command rv is a terminal tool for viewing code and local review.
// Requirements: docs/SPEC.md.
package main

import (
	"fmt"
	"io"
	"os"
	"time"

	tea "charm.land/bubbletea/v2"

	"rv/internal/app"
	"rv/internal/config"
)

// version is set at build time: -ldflags "-X main.version=…".
var version = "dev"

// processStart is taken as early as possible after the process starts (RUN-09).
var processStart = time.Now()

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, isTerminal))
}

// run runs rv and returns the exit code. isTTY checks a descriptor
// (0 is stdin, 1 is stdout); tests replace it.
func run(argv []string, stdout, stderr io.Writer, isTTY func(fd uintptr) bool) int {
	opts, err := parseArgs(argv)
	if err != nil {
		fmt.Fprintf(stderr, "rv: %v\nList of flags: rv --help\n", err)
		return 2
	}

	// These flags draw no UI, so they work without a terminal too:
	// rv --print-config > config.toml.
	switch {
	case opts.help:
		fmt.Fprint(stdout, usage)
		return 0
	case opts.version:
		fmt.Fprintf(stdout, "rv %s\n", version)
		return 0
	case opts.printConfig:
		fmt.Fprint(stdout, config.Sample)
		return 0
	}

	// RUN-07.
	if !isTTY(0) || !isTTY(1) {
		fmt.Fprintln(stderr, "rv: stdin and stdout must be a terminal: rv is an interactive program")
		return 1
	}

	cfg, warns := config.Load(opts.configPath)
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(stderr, "rv: %v\n", err)
		return 1
	}
	plan, err := app.Resolve(opts.args, cfg, cwd)
	if err != nil {
		fmt.Fprintf(stderr, "rv: %v\n", err)
		return 1
	}

	model := app.New(app.Options{
		Config:         cfg,
		ConfigWarnings: warns,
		Plan:           plan,
		StartupTrace:   opts.startupTrace,
	})
	p := tea.NewProgram(model, tea.WithColorProfile(app.ColorProfile(cfg.Color, os.Getenv)))
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(stderr, "rv: %v\n", err)
		return 1
	}
	if opts.startupTrace {
		// Time from process start to the first full frame (RUN-09, NFR-01).
		if model.FrameAt.IsZero() {
			fmt.Fprintln(stderr, "rv: no frame drawn: the terminal did not report its window size")
			return 1
		}
		ms := float64(model.FrameAt.Sub(processStart).Microseconds()) / 1000
		fmt.Fprintf(stderr, "rv: first frame in %.1f ms\n", ms)
	}
	return 0
}
