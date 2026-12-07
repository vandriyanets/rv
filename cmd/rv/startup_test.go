package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"testing"
	"time"

	"rv/internal/testgit"
)

// TestStartupLargeProject — приёмка этапа 1 (раздел 10, NFR-01): первый кадр
// на проекте из 50 000 файлов не дольше 50 мс, медиана 20 запусков.
// Нужен собранный бинарник и утилита script:
//
//	go build -o bin/rv ./cmd/rv && RV_BIN=$PWD/bin/rv go test -run TestStartupLargeProject -v ./cmd/rv
func TestStartupLargeProject(t *testing.T) {
	bin := os.Getenv("RV_BIN")
	if bin == "" {
		t.Skip("задайте RV_BIN — путь к собранному rv")
	}
	if _, err := exec.LookPath("script"); err != nil {
		t.Skip("нет утилиты script")
	}
	r := testgit.New(t)
	for d := 0; d < 500; d++ {
		dir := filepath.Join(r.Dir, fmt.Sprintf("pkg%03d", d))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		for f := 0; f < 100; f++ {
			name := filepath.Join(dir, fmt.Sprintf("file%03d.go", f))
			if err := os.WriteFile(name, []byte("package p\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	r.Commit("50 000 файлов")

	re := regexp.MustCompile(`первый кадр за ([0-9.]+) мс`)
	var times []float64
	for i := 0; i < 20; i++ {
		// script даёт rv псевдотерминал; размер окна задаётся явно.
		cmd := exec.Command("script", "-qec", "stty cols 120 rows 40; "+strconv.Quote(bin)+" --startup-trace", "/dev/null")
		cmd.Dir = r.Dir
		cmd.Env = append(os.Environ(), "TERM=xterm-256color")
		out, err := cmd.CombinedOutput()
		m := re.FindSubmatch(out)
		if err != nil || m == nil {
			t.Fatalf("запуск %d: %v\n%q", i+1, err, out)
		}
		ms, _ := strconv.ParseFloat(string(m[1]), 64)
		times = append(times, ms)
	}
	sort.Float64s(times)
	median := (times[9] + times[10]) / 2
	t.Logf("первый кадр: медиана %.1f мс, мин %.1f, макс %.1f (20 запусков)", median, times[0], times[19])
	if time.Duration(median*float64(time.Millisecond)) > 50*time.Millisecond {
		t.Errorf("медиана %.1f мс, бюджет 50 мс", median)
	}
}
