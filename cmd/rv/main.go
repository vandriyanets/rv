// Команда rv — консольная утилита для просмотра кода и локального ревью.
// Требования: docs/TZ.md.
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

// version подставляется при сборке: -ldflags "-X main.version=…".
var version = "dev"

// processStart — как можно раньше после старта процесса (RUN-09).
var processStart = time.Now()

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, isTerminal))
}

// run выполняет rv и возвращает код выхода. isTTY проверяет дескриптор
// (0 — stdin, 1 — stdout); в тестах его подменяют.
func run(argv []string, stdout, stderr io.Writer, isTTY func(fd uintptr) bool) int {
	opts, err := parseArgs(argv)
	if err != nil {
		fmt.Fprintf(stderr, "rv: %v\nСписок флагов: rv --help\n", err)
		return 2
	}

	// Эти флаги не рисуют интерфейс, поэтому работают и без терминала:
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
		fmt.Fprintln(stderr, "rv: stdin и stdout должны быть терминалом: rv — интерактивная программа")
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
		// Время от старта процесса до первого полного кадра (RUN-09, NFR-01).
		if model.FrameAt.IsZero() {
			fmt.Fprintln(stderr, "rv: кадр не построен: терминал не сообщил размер окна")
			return 1
		}
		ms := float64(model.FrameAt.Sub(processStart).Microseconds()) / 1000
		fmt.Fprintf(stderr, "rv: первый кадр за %.1f мс\n", ms)
	}
	return 0
}
