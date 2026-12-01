package main

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

// config is the user configuration stored in
// $XDG_CONFIG_HOME/golauncher/config.toml (usually ~/.config/golauncher/config.toml).
// The file is created with default content on the first run.
type config struct {
	// Language selects the interface language; see i18n.go for the list.
	Language string `toml:"language"`
	// BinDirs lists extra directories scanned for executables, in addition to $PATH.
	BinDirs []string `toml:"bin_dirs"`
	// Favorites lists entries pinned to the top of the list.
	Favorites []string `toml:"favorites"`
	// Custom lists user-defined entries.
	Custom []customEntry `toml:"custom"`
}

// customEntry is a manually added launcher entry.
type customEntry struct {
	Name     string   `toml:"name"`
	Command  string   `toml:"command"`
	Keywords []string `toml:"keywords"`
}

// defaultConfigTOML is written when the configuration file is missing.
const defaultConfigTOML = `# golauncher configuration.
#
# Location: $XDG_CONFIG_HOME/golauncher/config.toml
#           (usually ~/.config/golauncher/config.toml)

# Interface language: en, ru, fr, es, de, it, pt, zh, ja, ko.
language = "en"

# Extra directories scanned for executables, in addition to $PATH.
# "~" is expanded to the home directory.
bin_dirs = []

# Entries pinned to the top of the list. Matched case-insensitively against the
# application name, the binary name or a custom entry name.
favorites = []

# Manually added entries: they behave like any other launcher entry.
# Uncomment and edit to add your own commands.
#
# [[custom]]
# name = "My tool"
# command = "~/apps/mytool --some-flag"
# keywords = ["mytool", "tool"]
`

// defaultConfig returns the configuration used when the file is missing or
// cannot be parsed.
func defaultConfig() config {
	return config{Language: "en"}
}

// configPath resolves the configuration file path: the explicit override (from
// the -config flag) or $XDG_CONFIG_HOME/golauncher/config.toml.
func configPath(override string) (string, error) {
	if override != "" {
		return expandHome(strings.TrimSpace(override)), nil
	}
	if dir := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); dir != "" {
		return filepath.Join(dir, "golauncher", "config.toml"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "golauncher", "config.toml"), nil
}

// loadConfig reads the configuration file. A missing file is not an error: the
// default file is created and default values are returned. A parse error is
// returned as a human-readable message together with the defaults, so the
// launcher can still start and show the problem.
func loadConfig(override string) (config, string) {
	path, err := configPath(override)
	if err != nil {
		return defaultConfig(), "cannot resolve the config path: " + err.Error()
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			return defaultConfig(), "cannot read " + path + ": " + err.Error()
		}
		if werr := writeDefaultConfig(path); werr != nil {
			return defaultConfig(), "cannot create " + path + ": " + werr.Error()
		}
		return defaultConfig(), ""
	}

	cfg := defaultConfig()
	if _, err := toml.Decode(string(data), &cfg); err != nil {
		return defaultConfig(), "config error in " + path + ": " + err.Error()
	}
	cfg.normalize()
	return cfg, ""
}

// writeDefaultConfig creates the configuration file with default content.
func writeDefaultConfig(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	// The file may have been created by another instance in the meantime.
	if _, err := os.Stat(path); err == nil {
		return nil
	}
	return os.WriteFile(path, []byte(defaultConfigTOML), 0o644)
}

// normalize trims values, expands "~" in paths and drops empty entries.
func (c *config) normalize() {
	c.Language = strings.ToLower(strings.TrimSpace(c.Language))

	dirs := c.BinDirs[:0]
	for _, dir := range c.BinDirs {
		dir = strings.TrimSpace(expandHome(dir))
		if dir != "" {
			dirs = append(dirs, dir)
		}
	}
	c.BinDirs = dirs

	favs := c.Favorites[:0]
	for _, fav := range c.Favorites {
		if fav = strings.TrimSpace(fav); fav != "" {
			favs = append(favs, fav)
		}
	}
	c.Favorites = favs

	custom := c.Custom[:0]
	for _, entry := range c.Custom {
		entry.Name = strings.TrimSpace(entry.Name)
		entry.Command = strings.TrimSpace(entry.Command)
		if entry.Command == "" {
			continue
		}
		if entry.Name == "" {
			entry.Name = entry.Command
		}
		custom = append(custom, entry)
	}
	c.Custom = custom
}

// expandHome replaces a leading "~" with the user home directory.
func expandHome(path string) string {
	if path != "~" && !strings.HasPrefix(path, "~/") {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	if path == "~" {
		return home
	}
	return filepath.Join(home, path[2:])
}
