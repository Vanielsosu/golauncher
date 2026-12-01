package main

import (
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

// appImageDirs возвращает каталоги, в которых ищем AppImage-файлы.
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

// scanAppImages собирает найденные AppImage как записи лаунчера.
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

// isAppImageFile сообщает, что имя файла оканчивается на .appimage (регистр не важен).
func isAppImageFile(name string) bool {
	return strings.HasSuffix(strings.ToLower(name), ".appimage")
}

// appImageName превращает имя файла AppImage в человекочитаемое имя записи.
func appImageName(fileName string) string {
	// strip suffix case-insensitive
	if strings.HasSuffix(strings.ToLower(fileName), ".appimage") {
		fileName = fileName[:len(fileName)-len(".appimage")]
	}
	// Имя оставляем равным имени файла без суффикса: оно же служит «бинанарём»
	// записи, поэтому Tab и выделение по кандидату сходятся точно.
	return strings.TrimSpace(fileName)
}

// appImagePathFromExec выдёргивает путь к AppImage из строки Exec
// (с учётом кавычек и префикса env VAR=value).
func appImagePathFromExec(execLine string) (string, bool) {
	for _, f := range strings.Fields(cleanExec(execLine)) {
		f = strings.Trim(f, `'"`)
		if isAppImageFile(f) {
			return f, true
		}
	}
	return "", false
}

// appIdentity — «личность» приложения: имя в нижнем регистре без пунктуации.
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
