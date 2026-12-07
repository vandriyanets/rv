package main

import (
	"bytes"
	"os"
	"reflect"
	"strings"
	"testing"

	"rv/internal/config"
)

func TestParseArgs(t *testing.T) {
	tests := []struct {
		name string
		argv []string
		want options
	}{
		{"пусто", nil, options{}},
		{"пути", []string{"a", "b"}, options{args: []string{"a", "b"}}},
		{"config через пробел", []string{"--config", "x.toml"}, options{configPath: "x.toml"}},
		{"config через =", []string{"--config=x.toml"}, options{configPath: "x.toml"}},
		{"print-config", []string{"--print-config"}, options{printConfig: true}},
		{"startup-trace", []string{"--startup-trace"}, options{startupTrace: true}},
		{"version", []string{"--version"}, options{version: true}},
		{"help короткий", []string{"-h"}, options{help: true}},
		{"help длинный", []string{"--help"}, options{help: true}},
		{
			"флаги после путей",
			[]string{"proj", "--startup-trace", "feature/x"},
			options{startupTrace: true, args: []string{"proj", "feature/x"}},
		},
		{
			"после -- всё позиционное",
			[]string{"--version", "--", "--help", "-x"},
			options{version: true, args: []string{"--help", "-x"}},
		},
		{"одиночный дефис — позиционный", []string{"-"}, options{args: []string{"-"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseArgs(tt.argv)
			if err != nil {
				t.Fatalf("parseArgs(%q): ошибка %v", tt.argv, err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("parseArgs(%q) = %+v, want %+v", tt.argv, got, tt.want)
			}
		})
	}
}

func TestParseArgsErrors(t *testing.T) {
	tests := []struct {
		name    string
		argv    []string
		wantMsg string
	}{
		{"неизвестный длинный", []string{"--foo"}, `неизвестный флаг "--foo"`},
		{"неизвестный короткий", []string{"-x"}, `неизвестный флаг "-x"`},
		{"подсказка для одного дефиса", []string{"-version"}, "возможно, --version"},
		{"подсказка для -config", []string{"-config=x"}, "возможно, --config"},
		{"config без значения", []string{"--config"}, "нужен путь"},
		{"config с пустым значением", []string{"--config="}, "нужен путь"},
		{"config, за которым флаг", []string{"--config", "--version"}, "нужен путь"},
		{"значение у булева флага", []string{"--version=1"}, "не принимает значение"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := parseArgs(tt.argv)
			if err == nil {
				t.Fatalf("parseArgs(%q): ошибки нет", tt.argv)
			}
			if !strings.Contains(err.Error(), tt.wantMsg) {
				t.Errorf("parseArgs(%q): ошибка %q не содержит %q", tt.argv, err, tt.wantMsg)
			}
		})
	}
}

func TestRun(t *testing.T) {
	tty := func(uintptr) bool { return true }
	noTTY := func(uintptr) bool { return false }
	stdoutOnlyTTY := func(fd uintptr) bool { return fd == 1 }

	tests := []struct {
		name       string
		argv       []string
		isTTY      func(uintptr) bool
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{"справка без терминала", []string{"--help"}, noTTY, 0, "Использование:", ""},
		{"версия без терминала", []string{"--version"}, noTTY, 0, "rv dev\n", ""},
		{"неизвестный флаг", []string{"--nope"}, tty, 2, "", "rv --help"},
		{"нет терминала", nil, noTTY, 1, "", "должны быть терминалом"},
		{"stdin не терминал", nil, stdoutOnlyTTY, 1, "", "должны быть терминалом"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := run(tt.argv, &stdout, &stderr, tt.isTTY)
			if code != tt.wantCode {
				t.Errorf("код выхода %d, want %d (stderr: %q)", code, tt.wantCode, stderr.String())
			}
			if !strings.Contains(stdout.String(), tt.wantStdout) {
				t.Errorf("stdout %q не содержит %q", stdout.String(), tt.wantStdout)
			}
			if !strings.Contains(stderr.String(), tt.wantStderr) {
				t.Errorf("stderr %q не содержит %q", stderr.String(), tt.wantStderr)
			}
		})
	}
}

// --print-config работает и при выводе в файл или канал.
func TestRunPrintConfigWithoutTerminal(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"--print-config"}, &stdout, &stderr, func(uintptr) bool { return false })
	if code != 0 || stderr.Len() > 0 {
		t.Fatalf("код %d, stderr %q", code, stderr.String())
	}
	// CFG-05: вывод — пример настроек, который читается без предупреждений.
	if stdout.String() != config.Sample {
		t.Error("вывод не совпадает с config.Sample")
	}
	if _, warns := config.Parse(stdout.String()); len(warns) > 0 {
		t.Errorf("пример настроек с предупреждениями: %q", warns)
	}
}

func TestIsTerminalOnDevNull(t *testing.T) {
	f, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if isTerminal(f.Fd()) {
		t.Errorf("%s определён как терминал", os.DevNull)
	}
}
