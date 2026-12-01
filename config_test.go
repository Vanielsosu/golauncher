package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeConfig(t *testing.T, dir, body string) string {
	t.Helper()
	path := filepath.Join(dir, "golauncher", "config.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadConfigCreatesDefault(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)

	cfg, errMsg := loadConfig("")
	if errMsg != "" {
		t.Fatalf("unexpected error: %s", errMsg)
	}
	if cfg.Language != "en" {
		t.Fatalf("language = %q, want en", cfg.Language)
	}

	path := filepath.Join(dir, "golauncher", "config.toml")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("default config not created: %v", err)
	}
	for _, want := range []string{`language = "en"`, "bin_dirs", "favorites", "[[custom]]"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("default config lacks %q", want)
		}
	}
}

func TestLoadConfigParsesValues(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", t.TempDir())
	home, _ := os.UserHomeDir()

	writeConfig(t, dir, `language = "ru"
bin_dirs = ["~/apps/bin", " /opt/tools/bin "]
favorites = ["Firefox", " kitty "]

[[custom]]
name = "My tool"
command = "~/apps/mytool --flag"
keywords = ["mytool", "tool"]
`)

	cfg, errMsg := loadConfig("")
	if errMsg != "" {
		t.Fatalf("unexpected error: %s", errMsg)
	}
	if cfg.Language != "ru" {
		t.Errorf("language = %q", cfg.Language)
	}
	wantDirs := []string{filepath.Join(home, "apps", "bin"), "/opt/tools/bin"}
	if len(cfg.BinDirs) != len(wantDirs) {
		t.Fatalf("bin_dirs = %v", cfg.BinDirs)
	}
	for i, want := range wantDirs {
		if cfg.BinDirs[i] != want {
			t.Errorf("bin_dirs[%d] = %q, want %q", i, cfg.BinDirs[i], want)
		}
	}
	if len(cfg.Favorites) != 2 || cfg.Favorites[1] != "kitty" {
		t.Errorf("favorites = %v", cfg.Favorites)
	}
	if len(cfg.Custom) != 1 || cfg.Custom[0].Name != "My tool" || cfg.Custom[0].Keywords[1] != "tool" {
		t.Errorf("custom = %+v", cfg.Custom)
	}
}

func TestLoadConfigBadTOML(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	writeConfig(t, dir, "language = [this is not toml\n")

	cfg, errMsg := loadConfig("")
	if errMsg == "" {
		t.Fatal("expected an error message for a broken config")
	}
	if cfg.Language != "en" {
		t.Errorf("fallback language = %q", cfg.Language)
	}
}

func TestLoadConfigOverridePath(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "my.toml")
	if err := os.WriteFile(path, []byte(`language = "fr"`), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, errMsg := loadConfig(path)
	if errMsg != "" {
		t.Fatalf("unexpected error: %s", errMsg)
	}
	if cfg.Language != "fr" {
		t.Errorf("language = %q", cfg.Language)
	}
}

// modelWith builds a model from explicit entries, without touching the system.
func modelWith(cfg config, entries []Entry) model {
	m := model{
		cfg:       cfg,
		msg:       messagesFor(cfg.Language),
		all:       entries,
		filtered:  entries,
		tabIndex:  -1,
		flagCache: make(map[string]flagResult),
		loading:   make(map[string]bool),
		favorites: favoriteSet(cfg.Favorites),
	}
	m.refilter()
	return m
}

func TestCustomEntrySearchableAndRunnable(t *testing.T) {
	cfg := defaultConfig()
	cfg.Custom = []customEntry{{
		Name:     "My tool",
		Command:  "/bin/true --custom-flag",
		Keywords: []string{"mytool"},
	}}
	entries := appendCustomEntries(nil, cfg.Custom)
	m := modelWith(cfg, entries)

	for _, query := range []string{"mytool", "My tool"} {
		m.filter = query
		m.refilter()
		if len(m.filtered) == 0 || m.filtered[0].Name != "My tool" {
			t.Fatalf("query %q did not find the custom entry: %v", query, names(m))
		}
	}

	m.filter = "My tool"
	m.refilter()
	cmd, ok := m.target()
	if !ok || cmd != "/bin/true --custom-flag" {
		t.Fatalf("target = %q, want the custom command", cmd)
	}
}

func TestFavoritesPinnedToTop(t *testing.T) {
	cfg := defaultConfig()
	cfg.Favorites = []string{"Firefox"}
	entries := makeEntries(
		[2]string{"Files", "nautilus"},
		[2]string{"Firefox", "firefox"},
		[2]string{"Kitty", "kitty"},
	)
	m := modelWith(cfg, entries)
	m.filter = ""
	m.refilter()

	if len(m.filtered) == 0 {
		t.Fatal("empty list")
	}
	if m.filtered[0].Name != "Firefox" {
		t.Fatalf("first entry = %q, want the favorite", m.filtered[0].Name)
	}
	if !strings.Contains(m.View(), "★ Firefox") {
		t.Fatal("favorite marker is missing in the view")
	}
}

func TestFavoriteMatchesBinaryName(t *testing.T) {
	cfg := defaultConfig()
	cfg.Favorites = []string{"firefox"}
	entries := makeEntries(
		[2]string{"Web Browser", "firefox"},
		[2]string{"Files", "nautilus"},
	)
	m := modelWith(cfg, entries)
	m.filter = "firefox"
	m.refilter()
	if len(m.filtered) == 0 {
		t.Fatal("firefox entry not found")
	}
	if !m.isFavorite(m.filtered[0]) {
		t.Fatal("entry is not marked as a favorite by its binary name")
	}
}

func TestLanguageSelection(t *testing.T) {
	cases := map[string]string{
		"":        "Application launcher",
		"en":      "Application launcher",
		"ru":      "Лаунчер приложений",
		"fr":      "Lanceur d'applications",
		"es":      "Lanzador de aplicaciones",
		"de":      "Anwendungsstarter",
		"it":      "Avvio applicazioni",
		"pt":      "Iniciador de aplicativos",
		"zh":      "应用启动器",
		"ja":      "アプリケーションランチャー",
		"ko":      "애플리케이션 런처",
		"pt-BR":   "Iniciador de aplicativos",
		"zh_CN":   "应用启动器",
		"unknown": "Application launcher",
	}
	for code, want := range cases {
		cfg := defaultConfig()
		cfg.Language = code
		m := newModel(cfg, "")
		if m.msg.Title != want {
			t.Errorf("language %q: title = %q, want %q", code, m.msg.Title, want)
		}
	}
}

func TestConfigErrorIsShown(t *testing.T) {
	m := newModel(defaultConfig(), "boom")
	if !strings.Contains(m.message, "config error") || !strings.Contains(m.message, "boom") {
		t.Fatalf("message = %q", m.message)
	}
}

func TestConfigLanguageChangesMessages(t *testing.T) {
	cfg := defaultConfig()
	cfg.Language = "ru"
	m := newModel(cfg, "")
	if !strings.Contains(m.View(), "Лаунчер приложений") {
		t.Fatal("view is not localized")
	}
}

func TestPathBinDirsExtra(t *testing.T) {
	t.Setenv("PATH", "/usr/bin")
	dirs := pathBinDirs([]string{"/opt/extra/bin", "/usr/bin", ""})
	if !hasString(dirs, "/opt/extra/bin") {
		t.Fatalf("extra dir missing: %v", dirs)
	}
	seen := map[string]bool{}
	for _, d := range dirs {
		if seen[d] {
			t.Errorf("duplicate %q", d)
		}
		seen[d] = true
	}
}

func TestScanPathBinariesExtra(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "mycustombin"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", "/usr/bin")
	names := scanPathBinaries([]string{dir})
	if !hasString(names, "mycustombin") {
		t.Fatalf("custom binary not scanned: %v", names)
	}
}

func names(m model) []string {
	out := make([]string, 0, len(m.filtered))
	for _, e := range m.filtered {
		out = append(out, e.Name)
	}
	return out
}

// TestAllTranslationsComplete guards against a language added with missing
// strings: every field has to be non-empty.
func TestAllTranslationsComplete(t *testing.T) {
	if len(translations) < 10 {
		t.Fatalf("expected at least 10 languages, got %d", len(translations))
	}
	for code, msg := range translations {
		for name, value := range map[string]string{
			"Title":         msg.Title,
			"Search":        msg.Search,
			"Hint":          msg.Hint,
			"NothingFound":  msg.NothingFound,
			"LoadingBins":   msg.LoadingBins,
			"ManNotFound":   msg.ManNotFound,
			"NoFlags":       msg.NoFlags,
			"LoadingFlags":  msg.LoadingFlags,
			"ManFailed":     msg.ManFailed,
			"NotFoundClose": msg.NotFoundClose,
			"NotFound":      msg.NotFound,
			"Error":         msg.Error,
			"ConfigError":   msg.ConfigError,
		} {
			if value == "" {
				t.Errorf("%s: %s is empty", code, name)
			}
		}
	}
}

// TestLanguageFormatVerbs keeps the argument order consistent across languages.
func TestLanguageFormatVerbs(t *testing.T) {
	cases := []struct {
		name  string
		value func(messages) string
		verbs int
	}{
		{"ManNotFound", func(m messages) string { return m.ManNotFound }, 1},
		{"NoFlags", func(m messages) string { return m.NoFlags }, 2},
		{"LoadingFlags", func(m messages) string { return m.LoadingFlags }, 1},
		{"ManFailed", func(m messages) string { return m.ManFailed }, 2},
		{"NotFoundClose", func(m messages) string { return m.NotFoundClose }, 2},
		{"NotFound", func(m messages) string { return m.NotFound }, 1},
		{"Error", func(m messages) string { return m.Error }, 1},
		{"ConfigError", func(m messages) string { return m.ConfigError }, 1},
	}
	for code, msg := range translations {
		for _, c := range cases {
			if n := strings.Count(c.value(msg), "%s"); n != c.verbs {
				t.Errorf("%s.%s: %d verbs, want %d", code, c.name, n, c.verbs)
			}
		}
	}
}
