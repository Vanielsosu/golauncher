package main

import (
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

// appImageDirs returns the directories that are searched for AppImage files.
func appImageDirs() []string {
	dirs := []string{}
	seen := map[string]struct{}{}

	// 1. env var
	env := os.Getenv("GOLAUNCHER_APPIMAGE_DIRS")
	if env != "" {
		for _, p := range strings.Split(env, string(filepath.ListSeparator)) {
			if p == "" {
				continue
			}
			if !filepath.IsAbs(p) {
				continue
			}
			if _, ok := seen[p]; !ok {
				dirs = append(dirs, p)
				seen[p] = struct{}{}
			}
		}
	}

	// 2. home dirs
	home, err := os.UserHomeDir()
	if err == nil {
		for _, sub := range []string{"AppImages", "Applications", "AppImage"} {
			p := filepath.Join(home, sub)
			if _, ok := seen[p]; !ok {
				dirs = append(dirs, p)
				seen[p] = struct{}{}
			}
		}
	}

	// 3. /opt subdirs
	optEntries, err := os.ReadDir("/opt")
	if err == nil {
		for _, de := range optEntries {
			if !de.IsDir() {
				continue
			}
			p := filepath.Join("/opt", de.Name())
			if _, ok := seen[p]; !ok {
				dirs = append(dirs, p)
				seen[p] = struct{}{}
			}
		}
	}

	return dirs
}

// scanAppImages collects discovered AppImages as launcher entries.
func scanAppImages() []Entry {
	entries := []Entry{}
	seen := map[string]struct{}{}

	for _, dir := range appImageDirs() {
		deList, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, de := range deList {
			if de.IsDir() {
				continue
			}
			name := de.Name()
			if !isAppImageFile(name) {
				continue
			}
			info, err := de.Info()
			if err != nil {
				continue
			}
			if info.Mode().Perm()&0o111 == 0 {
				continue
			}
			fullPath := filepath.Join(dir, name)
			if _, ok := seen[fullPath]; ok {
				continue
			}
			e := Entry{Name: appImageName(name), Exec: fullPath, Path: fullPath}
			e.prepare()
			entries = append(entries, e)
			seen[fullPath] = struct{}{}
		}
	}
	return entries
}

// isAppImageFile reports whether the file name ends with .appimage (case-insensitive).
func isAppImageFile(name string) bool {
	return strings.HasSuffix(strings.ToLower(name), ".appimage")
}

// appImageName turns an AppImage file name into a human-readable entry name.
func appImageName(fileName string) string {
	// strip suffix case-insensitive
	if strings.HasSuffix(strings.ToLower(fileName), ".appimage") {
		fileName = fileName[:len(fileName)-len(".appimage")]
	}
	// The name is kept equal to the file name without the suffix: the same string
	// is used as the entry binary, so Tab and candidate selection match exactly.
	return strings.TrimSpace(fileName)
}

// appImagePathFromExec extracts the AppImage path from an Exec line
// (quotes and an env VAR=value prefix are taken into account).
func appImagePathFromExec(execLine string) (string, bool) {
	for _, f := range strings.Fields(cleanExec(execLine)) {
		f = strings.Trim(f, `'"`)
		if isAppImageFile(f) {
			return f, true
		}
	}
	return "", false
}

// appIdentity is the application "identity": lowercase name without punctuation.
// "osu!" → "osu", "linuxdeploy-plugin-appimage" → "linuxdeploypluginappimage".
func appIdentity(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}
