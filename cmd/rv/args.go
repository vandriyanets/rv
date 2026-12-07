package main

import (
	"fmt"
	"strings"
)

// options is the result of parsing the command line (RUN-06).
type options struct {
	configPath   string // --config
	printConfig  bool   // --print-config
	startupTrace bool   // --startup-trace
	version      bool   // --version
	help         bool   // -h, --help

	// args are the positional arguments in their original order: paths, aliases,
	// a file, a branch (RUN-01…05). Their meaning is decided later, once the config is known.
	args []string
}

// boolFlags are the flags without a value.
var boolFlags = map[string]func(*options){
	"--print-config":  func(o *options) { o.printConfig = true },
	"--startup-trace": func(o *options) { o.startupTrace = true },
	"--version":       func(o *options) { o.version = true },
	"--help":          func(o *options) { o.help = true },
	"-h":              func(o *options) { o.help = true },
}

const configFlag = "--config"

// parseArgs parses the command line arguments without os.Args[0].
//
// Flags may come before and after positional arguments. Everything after "--"
// is positional (a path that starts with "-"). A single "-" is a positional
// argument.
func parseArgs(argv []string) (options, error) {
	var o options
	for i := 0; i < len(argv); i++ {
		a := argv[i]
		switch {
		case a == "--":
			o.args = append(o.args, argv[i+1:]...)
			return o, nil
		case a == "-" || !strings.HasPrefix(a, "-"):
			o.args = append(o.args, a)
		case a == configFlag:
			if i+1 >= len(argv) || strings.HasPrefix(argv[i+1], "-") {
				return o, fmt.Errorf("flag %s needs a file path", configFlag)
			}
			i++
			o.configPath = argv[i]
		case strings.HasPrefix(a, configFlag+"="):
			v := strings.TrimPrefix(a, configFlag+"=")
			if v == "" {
				return o, fmt.Errorf("flag %s needs a file path", configFlag)
			}
			o.configPath = v
		default:
			name, _, hasValue := strings.Cut(a, "=")
			if set, ok := boolFlags[name]; ok {
				if hasValue {
					return o, fmt.Errorf("flag %s does not take a value", name)
				}
				set(&o)
				continue
			}
			return o, unknownFlagError(name)
		}
	}
	return o, nil
}

// unknownFlagError suggests the long form if the flag was written with one dash.
func unknownFlagError(name string) error {
	if !strings.HasPrefix(name, "--") {
		long := "-" + name
		if _, ok := boolFlags[long]; ok || long == configFlag {
			return fmt.Errorf("unknown flag %q, did you mean %s", name, long)
		}
	}
	return fmt.Errorf("unknown flag %q", name)
}

const usage = `rv: code viewer for local review in git repositories.

Usage:
  rv [flags] [path | alias | file]...
  rv [flags] <project> <branch>

Flags:
  --config <path>    settings file; default $XDG_CONFIG_HOME/rv/config.toml
                     or ~/.config/rv/config.toml
  --print-config     print a sample config with the default values
  --startup-trace    draw the first frame, print the startup time and exit
  --version          rv version
  -h, --help         this help

An argument after "--" is a path even if it starts with "-".
`
