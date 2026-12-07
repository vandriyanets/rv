package git

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"rv/internal/testgit"
)

// best — лучшее время из трёх запусков: так тест не зависит от случайной
// нагрузки на машину.
func best(t *testing.T, f func()) time.Duration {
	t.Helper()
	d := time.Hour
	for i := 0; i < 3; i++ {
		start := time.Now()
		f()
		d = min(d, time.Since(start))
	}
	return d
}

// NFR-04: файлы из N ≤ 100 последних коммитов — не дольше 300 мс.
func TestRecentFilesBudget(t *testing.T) {
	if testing.Short() {
		t.Skip("долгая подготовка репозитория")
	}
	r := testgit.New(t)
	for i := 0; i < 100; i++ {
		files := map[string]string{}
		for j := 0; j < 5; j++ {
			files[fmt.Sprintf("pkg%02d/f%03d_%d.go", i%10, i, j)] = fmt.Sprintf("package pkg // %d\n", i)
		}
		r.CommitFiles(fmt.Sprintf("коммит %d", i), files)
	}
	run := Runner{Dir: r.Dir}
	var files []string
	d := best(t, func() {
		var err error
		if files, err = run.RecentFiles(ctx, 100); err != nil {
			t.Fatal(err)
		}
	})
	if len(files) != 500 {
		t.Errorf("файлов %d, ожидалось 500", len(files))
	}
	t.Logf("N=100: %s", d)
	if d > 300*time.Millisecond {
		t.Errorf("фильтр N=100 занял %s, бюджет 300 мс", d)
	}
}

// NFR-05: список из 1000 веток — не дольше 300 мс.
func TestBranchesBudget(t *testing.T) {
	r := testgit.New(t)
	var shas []string
	for i := 0; i < 10; i++ {
		shas = append(shas, strings.TrimSpace(r.CommitFiles(fmt.Sprintf("коммит %d", i), map[string]string{"a.txt": fmt.Sprint(i)})))
	}
	// Ветки — файлы ссылок: так подготовка не запускает git тысячу раз.
	heads := filepath.Join(r.Dir, ".git", "refs", "heads", "feature")
	if err := os.MkdirAll(heads, 0o755); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 999; i++ {
		ref := filepath.Join(heads, fmt.Sprintf("task-%04d", i))
		if err := os.WriteFile(ref, []byte(shas[i%len(shas)]+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run := Runner{Dir: r.Dir}
	var bs []Branch
	d := best(t, func() {
		var err error
		if bs, err = run.Branches(ctx); err != nil {
			t.Fatal(err)
		}
	})
	if len(bs) != 1000 {
		t.Errorf("веток %d, ожидалось 1000", len(bs))
	}
	t.Logf("1000 веток: %s", d)
	if d > 300*time.Millisecond {
		t.Errorf("список веток занял %s, бюджет 300 мс", d)
	}
}
