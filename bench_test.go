package main

import (
	"os"
	"path/filepath"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestParseDesktopFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "app.desktop")
	content := `[Desktop Entry]
Name=Firefox
Exec=firefox %u
NoDisplay=false
`
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	e, ok := parseDesktopFile(p)
	if !ok {
		t.Fatal("ожидался разбор файла")
	}
	if e.Name != "Firefox" {
		t.Fatalf("Name = %q", e.Name)
	}
	if got := cleanExec(e.Exec); got != "firefox" {
		t.Fatalf("cleanExec = %q", got)
	}
}

func TestParseDesktopFileHidden(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "hidden.desktop")
	content := "[Desktop Entry]\nName=X\nExec=x\nHidden=true\n"
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ok := parseDesktopFile(p); ok {
		t.Fatal("Hidden=true должен отбрасывать запись")
	}
}

func TestLevenshtein(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"", "", 0},
		{"abc", "", 3},
		{"firefox", "firefox", 0},
		{"firefox", "firefx", 1},
		{"kitty", "kittz", 1},
	}
	for _, c := range cases {
		if got := levenshtein(c.a, c.b); got != c.want {
			t.Errorf("levenshtein(%q,%q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func BenchmarkScanDesktopFiles(b *testing.B) {
	for i := 0; i < b.N; i++ {
		if n := len(scanDesktopFiles()); n == 0 {
			b.Fatal("пустой список .desktop")
		}
	}
}

func BenchmarkScanPathBinaries(b *testing.B) {
	for i := 0; i < b.N; i++ {
		if n := len(scanPathBinaries(nil)); n == 0 {
			b.Fatal("пустой список бинарей")
		}
	}
}

func BenchmarkInitialModel(b *testing.B) {
	for i := 0; i < b.N; i++ {
		m := initialModel()
		if len(m.all) == 0 {
			b.Fatal("пустой список записей")
		}
	}
}

func BenchmarkRefilter(b *testing.B) {
	m := initialModel()
	queries := []string{"f", "fi", "fir", "fire", "firef", "firefox", "term", "k"}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m.filter = queries[i%len(queries)]
		m.refilter()
	}
}

// BenchmarkKeystrokes simulates typing in the launcher: Update + View per key.
func BenchmarkKeystrokes(b *testing.B) {
	keys := []tea.KeyMsg{
		{Type: tea.KeyRunes, Runes: []rune("f")},
		{Type: tea.KeyRunes, Runes: []rune("i")},
		{Type: tea.KeyRunes, Runes: []rune("r")},
		{Type: tea.KeyRunes, Runes: []rune("e")},
		{Type: tea.KeyBackspace},
		{Type: tea.KeyDown},
		{Type: tea.KeyRunes, Runes: []rune("ф")},
	}
	m := initialModel()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		next, _ := m.Update(keys[i%len(keys)])
		m = next.(model)
		_ = m.View()
	}
}

// BenchmarkLaunch measures launching a trivial process. It used to take ~300 ms
// (launch waited on a timer); now ~1 ms (fork+exec only).
func BenchmarkLaunch(b *testing.B) {
	for i := 0; i < b.N; i++ {
		// "sleep 2" behaves like a normal GUI app: it outlives the 300 ms threshold.
		if err := launch("sleep 2"); err != nil {
			b.Fatal(err)
		}
	}
}
