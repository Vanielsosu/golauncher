package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDesktopDirsHonorsXDG(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	t.Setenv("XDG_DATA_DIRS", "/a/share:/b/share")

	dirs := desktopDirs()
	if len(dirs) == 0 || dirs[0] != filepath.Join(home, "data", "applications") {
		t.Fatalf("первым должен быть пользовательский каталог, получено %v", dirs)
	}
	want := []string{
		"/a/share/applications",
		"/b/share/applications",
		"/var/lib/flatpak/exports/share/applications",
		filepath.Join(home, ".local/share/flatpak/exports/share/applications"),
	}
	for _, w := range want {
		if !containsString(dirs, w) {
			t.Errorf("нет каталога %q в %v", w, dirs)
		}
	}
	seen := map[string]bool{}
	for _, d := range dirs {
		if seen[d] {
			t.Errorf("дубликат каталога %q", d)
		}
		seen[d] = true
	}
}

func TestDesktopDirsDefaults(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("XDG_DATA_DIRS", "")
	dirs := desktopDirs()
	for _, w := range []string{"/usr/local/share/applications", "/usr/share/applications"} {
		if !containsString(dirs, w) {
			t.Errorf("нет каталога по умолчанию %q в %v", w, dirs)
		}
	}
}

func TestScanFindsFlatpakEntry(t *testing.T) {
	root := t.TempDir()
	apps := filepath.Join(root, "applications")
	if err := os.MkdirAll(apps, 0o755); err != nil {
		t.Fatal(err)
	}
	desktop := `[Desktop Entry]
Name=Test Flatpak App
Exec=flatpak run --branch=stable --command=testapp --file-forwarding org.test.App @@u %U @@
`
	if err := os.WriteFile(filepath.Join(apps, "org.test.App.desktop"), []byte(desktop), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_DATA_DIRS", root)

	var found *Entry
	entries := scanDesktopFiles()
	for i := range entries {
		if entries[i].Name == "Test Flatpak App" {
			found = &entries[i]
			break
		}
	}
	if found == nil {
		t.Fatal("Flatpak-запись не найдена при сканировании XDG_DATA_DIRS")
	}
	if got := binNameOf(found.Exec); got != "org.test.App" {
		t.Errorf("binNameOf = %q, ожидался идентификатор приложения", got)
	}
	if got := cleanExec(found.Exec); got != "flatpak run --branch=stable --command=testapp org.test.App" {
		t.Errorf("cleanExec = %q", got)
	}
}

func TestPathBinDirs(t *testing.T) {
	t.Setenv("PATH", "/usr/local/bin:/opt/x/bin::rel/path:/usr/bin")
	dirs := pathBinDirs(nil)
	for _, w := range []string{"/usr/local/bin", "/opt/x/bin", "/usr/bin"} {
		if !containsString(dirs, w) {
			t.Errorf("нет каталога %q в %v", w, dirs)
		}
	}
	if containsString(dirs, "rel/path") || containsString(dirs, "") {
		t.Errorf("относительный/пустой путь не должен попадать в список: %v", dirs)
	}
	seen := map[string]bool{}
	for _, d := range dirs {
		if seen[d] {
			t.Errorf("дубликат %q", d)
		}
		seen[d] = true
	}
}

func TestSanitizeExec(t *testing.T) {
	cases := []struct{ in, want string }{
		{"flatpak run --file-forwarding org.foo.Bar @@u %U @@", "flatpak run org.foo.Bar"},
		{"/usr/bin/flatpak run --command=x org.foo.Bar @@ @@", "/usr/bin/flatpak run --command=x org.foo.Bar"},
		{"firefox %u", "firefox"},
		{"sh -c 'echo @@'", "sh -c 'echo @@'"},
		{"flatpak run org.foo.Bar", "flatpak run org.foo.Bar"},
	}
	for _, c := range cases {
		if got := cleanExec(c.in); got != c.want {
			t.Errorf("cleanExec(%q) = %q, ожидалось %q", c.in, got, c.want)
		}
	}
}

func TestBinNameOf(t *testing.T) {
	cases := []struct{ in, want string }{
		{"/usr/bin/firefox %u", "firefox"},
		{"kitty --single-instance", "kitty"},
		{"flatpak run --branch=stable --command=baobab --file-forwarding org.gnome.baobab @@u %U @@", "org.gnome.baobab"},
		{"flatpak run org.mozilla.firefox", "org.mozilla.firefox"},
	}
	for _, c := range cases {
		if got := binNameOf(c.in); got != c.want {
			t.Errorf("binNameOf(%q) = %q, ожидалось %q", c.in, got, c.want)
		}
	}
}

func containsString(list []string, want string) bool {
	for _, s := range list {
		if strings.EqualFold(s, want) {
			return true
		}
	}
	return false
}
