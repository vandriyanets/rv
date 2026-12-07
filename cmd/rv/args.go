package main

import (
	"fmt"
	"strings"
)

// options — результат разбора командной строки (RUN-06).
type options struct {
	configPath   string // --config
	printConfig  bool   // --print-config
	startupTrace bool   // --startup-trace
	version      bool   // --version
	help         bool   // -h, --help

	// args — позиционные аргументы в исходном порядке: пути, алиасы, файл,
	// ветка (RUN-01…05). Их смысл определяется позже, когда известен конфиг.
	args []string
}

// boolFlags — флаги без значения.
var boolFlags = map[string]func(*options){
	"--print-config":  func(o *options) { o.printConfig = true },
	"--startup-trace": func(o *options) { o.startupTrace = true },
	"--version":       func(o *options) { o.version = true },
	"--help":          func(o *options) { o.help = true },
	"-h":              func(o *options) { o.help = true },
}

const configFlag = "--config"

// parseArgs разбирает аргументы командной строки без os.Args[0].
//
// Флаги можно писать до и после позиционных аргументов. После "--" всё
// считается позиционными аргументами (путь, начинающийся с "-"). Одиночный
// "-" — позиционный аргумент.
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
				return o, fmt.Errorf("флагу %s нужен путь к файлу", configFlag)
			}
			i++
			o.configPath = argv[i]
		case strings.HasPrefix(a, configFlag+"="):
			v := strings.TrimPrefix(a, configFlag+"=")
			if v == "" {
				return o, fmt.Errorf("флагу %s нужен путь к файлу", configFlag)
			}
			o.configPath = v
		default:
			name, _, hasValue := strings.Cut(a, "=")
			if set, ok := boolFlags[name]; ok {
				if hasValue {
					return o, fmt.Errorf("флаг %s не принимает значение", name)
				}
				set(&o)
				continue
			}
			return o, unknownFlagError(name)
		}
	}
	return o, nil
}

// unknownFlagError подсказывает длинную форму, если флаг написан с одним дефисом.
func unknownFlagError(name string) error {
	if !strings.HasPrefix(name, "--") {
		long := "-" + name
		if _, ok := boolFlags[long]; ok || long == configFlag {
			return fmt.Errorf("неизвестный флаг %q, возможно, %s", name, long)
		}
	}
	return fmt.Errorf("неизвестный флаг %q", name)
}

const usage = `rv — просмотр кода и локальное ревью в git-репозиториях.

Использование:
  rv [флаги] [путь | алиас | файл]...
  rv [флаги] <проект> <ветка>

Флаги:
  --config <путь>    файл настроек; по умолчанию $XDG_CONFIG_HOME/rv/config.toml
                     или ~/.config/rv/config.toml
  --print-config     вывести пример настроек со значениями по умолчанию
  --startup-trace    нарисовать первый кадр, вывести время старта и выйти
  --version          версия rv
  -h, --help         эта справка

Аргумент после "--" считается путём, даже если начинается с "-".
`
