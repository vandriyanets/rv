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

// TestStartupLargeProject is the stage 1 acceptance check (section 10, NFR-01):
// the first frame on a project with 50,000 files within 50 ms, median of 20 runs.
// It needs a built binary and the script utility:
//
//	go build -o bin/rv ./cmd/rv && RV_BIN=$PWD/bin/rv go test -run TestStartupLargeProject -v ./cmd/rv
func TestStartupLargeProject(t *testing.T) {
	bin := os.Getenv("RV_BIN")
	if bin == "" {
		t.Skip("set RV_BIN to the path of a built rv")
	}
	if _, err := exec.LookPath("script"); err != nil {
		t.Skip("no script utility")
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
	r.Commit("50,000 files")

	re := regexp.MustCompile(`first frame in ([0-9.]+) ms`)
	var times []float64
	for i := 0; i < 20; i++ {
		// script gives rv a pseudo-terminal; the window size is set explicitly.
		cmd := exec.Command("script", "-qec", "stty cols 120 rows 40; "+strconv.Quote(bin)+" --startup-trace", "/dev/null")
		cmd.Dir = r.Dir
		cmd.Env = append(os.Environ(), "TERM=xterm-256color")
		out, err := cmd.CombinedOutput()
		m := re.FindSubmatch(out)
		if err != nil || m == nil {
			t.Fatalf("run %d: %v\n%q", i+1, err, out)
		}
		ms, _ := strconv.ParseFloat(string(m[1]), 64)
		times = append(times, ms)
	}
	sort.Float64s(times)
	median := (times[9] + times[10]) / 2
	t.Logf("first frame: median %.1f ms, min %.1f, max %.1f (20 runs)", median, times[0], times[19])
	if time.Duration(median*float64(time.Millisecond)) > 50*time.Millisecond {
		t.Errorf("median %.1f ms, budget 50 ms", median)
	}
}
