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
		{"empty", nil, options{}},
		{"paths", []string{"a", "b"}, options{args: []string{"a", "b"}}},
		{"config with a space", []string{"--config", "x.toml"}, options{configPath: "x.toml"}},
		{"config with =", []string{"--config=x.toml"}, options{configPath: "x.toml"}},
		{"print-config", []string{"--print-config"}, options{printConfig: true}},
		{"startup-trace", []string{"--startup-trace"}, options{startupTrace: true}},
		{"version", []string{"--version"}, options{version: true}},
		{"short help", []string{"-h"}, options{help: true}},
		{"long help", []string{"--help"}, options{help: true}},
		{
			"flags after paths",
			[]string{"proj", "--startup-trace", "feature/x"},
			options{startupTrace: true, args: []string{"proj", "feature/x"}},
		},
		{
			"everything after -- is positional",
			[]string{"--version", "--", "--help", "-x"},
			options{version: true, args: []string{"--help", "-x"}},
		},
		{"single dash is positional", []string{"-"}, options{args: []string{"-"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseArgs(tt.argv)
			if err != nil {
				t.Fatalf("parseArgs(%q): error %v", tt.argv, err)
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
		{"unknown long", []string{"--foo"}, `unknown flag "--foo"`},
		{"unknown short", []string{"-x"}, `unknown flag "-x"`},
		{"hint for a single dash", []string{"-version"}, "did you mean --version"},
		{"hint for -config", []string{"-config=x"}, "did you mean --config"},
		{"config without a value", []string{"--config"}, "needs a file path"},
		{"config with an empty value", []string{"--config="}, "needs a file path"},
		{"config followed by a flag", []string{"--config", "--version"}, "needs a file path"},
		{"value for a bool flag", []string{"--version=1"}, "does not take a value"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := parseArgs(tt.argv)
			if err == nil {
				t.Fatalf("parseArgs(%q): no error", tt.argv)
			}
			if !strings.Contains(err.Error(), tt.wantMsg) {
				t.Errorf("parseArgs(%q): error %q does not contain %q", tt.argv, err, tt.wantMsg)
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
		{"help without a terminal", []string{"--help"}, noTTY, 0, "Usage:", ""},
		{"version without a terminal", []string{"--version"}, noTTY, 0, "rv dev\n", ""},
		{"unknown flag", []string{"--nope"}, tty, 2, "", "rv --help"},
		{"no terminal", nil, noTTY, 1, "", "must be a terminal"},
		{"stdin is not a terminal", nil, stdoutOnlyTTY, 1, "", "must be a terminal"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := run(tt.argv, &stdout, &stderr, tt.isTTY)
			if code != tt.wantCode {
				t.Errorf("exit code %d, want %d (stderr: %q)", code, tt.wantCode, stderr.String())
			}
			if !strings.Contains(stdout.String(), tt.wantStdout) {
				t.Errorf("stdout %q does not contain %q", stdout.String(), tt.wantStdout)
			}
			if !strings.Contains(stderr.String(), tt.wantStderr) {
				t.Errorf("stderr %q does not contain %q", stderr.String(), tt.wantStderr)
			}
		})
	}
}

// --print-config works when the output goes to a file or a pipe.
func TestRunPrintConfigWithoutTerminal(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"--print-config"}, &stdout, &stderr, func(uintptr) bool { return false })
	if code != 0 || stderr.Len() > 0 {
		t.Fatalf("code %d, stderr %q", code, stderr.String())
	}
	// CFG-05: the output is a sample config that reads without warnings.
	if stdout.String() != config.Sample {
		t.Error("output does not match config.Sample")
	}
	if _, warns := config.Parse(stdout.String()); len(warns) > 0 {
		t.Errorf("sample config has warnings: %q", warns)
	}
}

func TestIsTerminalOnDevNull(t *testing.T) {
	f, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if isTerminal(f.Fd()) {
		t.Errorf("%s detected as a terminal", os.DevNull)
	}
}
