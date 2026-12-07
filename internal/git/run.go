// Пакет git — единственное место, откуда rv запускает git (GIT-01).
//
// Каждая команда до запуска проходит белый список (раздел 6 ТЗ). Команды
// чтения ограничены таймаутом, команды, меняющие рабочую папку, не
// прерываются: прерванный switch оставил бы дерево наполовину переключённым.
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

// ReadTimeout — таймаут команд чтения (GIT-03).
const ReadTimeout = 30 * time.Second

// Runner запускает git в папке Dir.
type Runner struct {
	Dir string
}

// Error — git завершился с ошибкой.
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

// Message — полный текст ошибки git для окна (BR-05).
func (e *Error) Message() string {
	if s := strings.TrimSpace(e.Stderr); s != "" {
		return s
	}
	if e.Err != nil {
		return e.Err.Error()
	}
	return fmt.Sprintf("git %s завершился с кодом %d", e.Args[0], e.ExitCode)
}

// ErrGitNotFound — git нет в PATH.
var ErrGitNotFound = errors.New("git не найден в PATH: установите git 2.23 или новее")

// Run проверяет команду по белому списку и выполняет её. Команды чтения
// прерываются по ctx и через ReadTimeout; меняющие — нет.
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
		// Меняющая команда доводится до конца даже при выходе из rv.
		ctx = context.Background()
	}
	full := append([]string{"-c", "core.quotepath=off", "-c", "color.ui=false"}, args...)
	cmd := exec.CommandContext(ctx, "git", full...)
	cmd.Dir = r.Dir
	cmd.Env = Environ(os.Environ())
	// Без управляющего терминала ssh, gpg и помощники паролей не могут
	// спросить пароль поверх интерфейса; stdin — /dev/null.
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
			gerr.Stderr = fmt.Sprintf("нет ответа за %s", ReadTimeout)
		}
		return stdout.Bytes(), gerr
	}
	return stdout.Bytes(), nil
}

// Environ возвращает окружение для git (GIT-02). Переменные, которые
// привязали бы git к чужому репозиторию, убираются.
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
