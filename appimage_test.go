package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIsAppImageFile(t *testing.T) {
	yes := []string{"a.appimage", "B.AppImage", "c.APPIMAGE", "d.appimage"}
	no := []string{"d.txt", "e.appimage.bak", "", ".appimage.bak", "appimage"}
	for _, n := range yes {
		if !isAppImageFile(n) {
			t.Errorf("isAppImageFile(%q) = false, ожидалось true", n)
		}
	}
	for _, n := range no {
		if isAppImageFile(n) {
			t.Errorf("isAppImageFile(%q) = true, ожидалось false", n)
		}
	}
}

func TestAppImageName(t *testing.T) {
	cases := []struct{ in, want string }{
		{"MyApp-1.2.AppImage", "MyApp-1.2"},
		{"foo_bar.appimage", "foo_bar"},
		{"x.APPIMAGE", "x"},
		{"with space.appimage", "with space"},
	}
	for _, c := range cases {
		if got := appImageName(c.in); got != c.want {
			t.Errorf("appImageName(%q) = %q, ожидалось %q", c.in, got, c.want)
		}
	}
}

func TestAppImageDirs(t *testing.T) {
	home := t.TempDir()
	custom := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GOLAUNCHER_APPIMAGE_DIRS", custom)

	dirs := appImageDirs()
	want := []string{custom, filepath.Join(home, "AppImages"), filepath.Join(home, "Applications")}
	for _, w := range want {
		if !hasString(dirs, w) {
			t.Errorf("нет каталога %q в %v", w, dirs)
		}
	}
	seen := map[string]bool{}
	for _, d := range dirs {
		if !filepath.IsAbs(d) {
			t.Errorf("не абсолютный путь %q", d)
		}
		if seen[d] {
			t.Errorf("дубликат %q", d)
		}
		seen[d] = true
	}
}

func TestScanAppImages(t *testing.T) {
	root := t.TempDir()
	files := map[string]os.FileMode{
		"one.appimage":    0o755,
		"two.AppImage":    0o755,
		"note.txt":        0o644,
		"noexec.appimage": 0o644,
	}
	for name, mode := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte("x"), mode); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(root, "sub.appimage"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GOLAUNCHER_APPIMAGE_DIRS", root)

	entries := scanAppImages()
	if len(entries) != 2 {
		t.Fatalf("найдено %d записей, ожидалось 2: %+v", len(entries), entries)
	}
	byName := map[string]Entry{}
	for _, e := range entries {
		byName[e.Name] = e
	}
	for _, name := range []string{"one", "two"} {
		e, ok := byName[name]
		if !ok {
			t.Fatalf("нет записи %q", name)
		}
		if e.Exec != e.Path {
			t.Errorf("%s: Exec=%q Path=%q", name, e.Exec, e.Path)
		}
		if !filepath.IsAbs(e.Exec) || !strings.Contains(e.Exec, root) {
			t.Errorf("%s: Exec=%q не из %q", name, e.Exec, root)
		}
	}
}

// TestAppImagesIntegrated: initialModel picks AppImage files up as entries
// and scanBinsCmd adds their names to the Tab candidates.
func TestAppImagesIntegrated(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "uniq-app.appimage"), []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GOLAUNCHER_APPIMAGE_DIRS", root)

	m := initialModel()
	var found *Entry
	for i := range m.all {
		if m.all[i].Name == "uniq-app" {
			found = &m.all[i]
			break
		}
	}
	if found == nil {
		t.Fatal("AppImage не попал в список записей")
	}
	if found.binLower != "uniq-app" {
		t.Errorf("binLower = %q, ожидалось имя без суффикса", found.binLower)
	}

	msg, ok := scanBinsCmd().(binNamesMsg)
	if !ok {
		t.Fatal("scanBinsCmd вернул не binNamesMsg")
	}
	if !hasString(msg.names, "uniq-app") {
		t.Fatal("имя AppImage отсутствует среди кандидатов Tab")
	}
}

// TestAppImageDeduplicated: an AppImage referenced by .desktop is not duplicated.
func TestAppImageDeduplicated(t *testing.T) {
	imgDir := t.TempDir()
	img := filepath.Join(imgDir, "dup-app.appimage")
	if err := os.WriteFile(img, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	apps := filepath.Join(t.TempDir(), "applications")
	if err := os.MkdirAll(apps, 0o755); err != nil {
		t.Fatal(err)
	}
	desktop := "[Desktop Entry]\nName=Dup App\nExec=env FOO=1 " + img + " %U\n"
	if err := os.WriteFile(filepath.Join(apps, "dup-app.desktop"), []byte(desktop), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_DATA_DIRS", filepath.Dir(apps))
	t.Setenv("GOLAUNCHER_APPIMAGE_DIRS", imgDir)

	m := initialModel()
	count := 0
	for i := range m.all {
		e := &m.all[i]
		if filepath.Clean(e.Path) == filepath.Clean(img) || strings.Contains(e.lowerExec(), strings.ToLower(filepath.Clean(img))) {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("записей про один AppImage: %d, ожидалась 1", count)
	}
}

func hasString(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

func TestAppIdentity(t *testing.T) {
	cases := map[string]string{
		"osu!":                        "osu",
		"linuxdeploy-plugin-appimage": "linuxdeploypluginappimage",
		"Morasooma Fonts":             "morasoomafonts",
		"":                            "",
	}
	for in, want := range cases {
		if got := appIdentity(in); got != want {
			t.Errorf("appIdentity(%q) = %q, ожидалось %q", in, got, want)
		}
	}
}

func TestAppImagePathFromExec(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"env FOO=1 '/tmp/a.appimage' %u", "/tmp/a.appimage", true},
		{"/tmp/b.AppImage", "/tmp/b.AppImage", true},
		{"firefox %u", "", false},
	}
	for _, c := range cases {
		got, ok := appImagePathFromExec(c.in)
		if got != c.want || ok != c.ok {
			t.Errorf("appImagePathFromExec(%q) = (%q,%v), ожидалось (%q,%v)", c.in, got, ok, c.want, c.ok)
		}
	}
}

// TestAppImageIdentityDedupe: a raw AppImage copy with a different file name is
// not added when .desktop already launches an AppImage of the same application.
func TestAppImageIdentityDedupe(t *testing.T) {
	imgDir := t.TempDir()
	integrated := filepath.Join(imgDir, "osu!.appimage_2026.appimage")
	raw := filepath.Join(imgDir, "osu.appimage")
	for _, p := range []string{integrated, raw} {
		if err := os.WriteFile(p, []byte("x"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	apps := filepath.Join(t.TempDir(), "applications")
	if err := os.MkdirAll(apps, 0o755); err != nil {
		t.Fatal(err)
	}
	desktop := "[Desktop Entry]\nName=osu!\nExec=env FOO=1 '" + integrated + "' %u\n"
	if err := os.WriteFile(filepath.Join(apps, "osu.desktop"), []byte(desktop), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_DATA_DIRS", filepath.Dir(apps))
	t.Setenv("GOLAUNCHER_APPIMAGE_DIRS", imgDir)

	m := initialModel()
	for i := range m.all {
		if filepath.Clean(m.all[i].Path) == filepath.Clean(raw) {
			t.Fatalf("сырой AppImage добавлен как отдельная запись: %+v", m.all[i])
		}
	}
	found := false
	for i := range m.all {
		if m.all[i].Name == "osu!" {
			found = true
		}
	}
	if !found {
		t.Fatal("запись из .desktop должна остаться")
	}
}

// TestAppImageKeptWhenIntegrationBroken: when the integration points at a deleted
// file, the working AppImage still makes it into the list.
func TestAppImageKeptWhenIntegrationBroken(t *testing.T) {
	imgDir := t.TempDir()
	working := filepath.Join(imgDir, "app.appimage")
	if err := os.WriteFile(working, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(imgDir, "gone.appimage")
	apps := filepath.Join(t.TempDir(), "applications")
	if err := os.MkdirAll(apps, 0o755); err != nil {
		t.Fatal(err)
	}
	desktop := "[Desktop Entry]\nName=app\nExec=env FOO=1 '" + missing + "' %u\n"
	if err := os.WriteFile(filepath.Join(apps, "app.desktop"), []byte(desktop), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_DATA_DIRS", filepath.Dir(apps))
	t.Setenv("GOLAUNCHER_APPIMAGE_DIRS", imgDir)

	m := initialModel()
	for i := range m.all {
		if filepath.Clean(m.all[i].Path) == filepath.Clean(working) {
			return
		}
	}
	t.Fatal("рабочий AppImage потерян из-за сломанной .desktop-интеграции")
}
