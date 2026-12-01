package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
)

var fieldCodeRe = regexp.MustCompile(`%[fFuUdDnNickvm]`)

func cleanExec(raw string) string {
	return sanitizeExec(strings.TrimSpace(fieldCodeRe.ReplaceAllString(raw, "")))
}

// sanitizeExec убирает из команды Flatpak маркеры file-forwarding, которые
// имеют смысл только при разворачивании .desktop файловым менеджером:
//
//	flatpak run … --file-forwarding org.foo.Bar @@u %U @@  →  flatpak run … org.foo.Bar
//
// Без этого прямой запуск Exec из .desktop падал бы на аргументах "@@u"/"@@".
// Для команд, которые не являются вызовом flatpak, строка не меняется.
func sanitizeExec(cmd string) string {
	if !strings.Contains(cmd, "@@") && !strings.Contains(cmd, "--file-forwarding") {
		return cmd
	}
	fields := strings.Fields(cmd)
	if len(fields) == 0 || filepath.Base(fields[0]) != "flatpak" {
		return cmd
	}
	out := fields[:0]
	for _, f := range fields {
		if f == "--file-forwarding" || strings.HasPrefix(f, "@@") {
			continue
		}
		out = append(out, f)
	}
	return strings.Join(out, " ")
}

// isNotFound сообщает, что ошибка запуска — «команда не найдена в $PATH».
func isNotFound(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, exec.ErrNotFound) {
		return true
	}
	// На разных платформах/шеллах текст может отличаться.
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "executable file not found") ||
		strings.Contains(s, "not found in $path") ||
		strings.Contains(s, "no such file or directory")
}

// needsShell сообщает, что строку нужно отдать шеллу (перенаправления, пайпы,
// кавычки и т.п.). Проверка дешёвая и выполняется один раз на запуск.
func needsShell(line string) bool {
	return strings.ContainsAny(line, " \t|&;<>()$`\"'")
}

// launch запускает строку команды, не дожидаясь её завершения.
//
// Раньше здесь был select с таймером на 300 мс, и Enter закрывал лаунчер
// только через 300 мс после фактического запуска. Ожидание было не нужно:
// единственная полезная ошибка — «команда не найдена», а её возвращает
// cmd.Start() сразу.
func launch(line string) error {
	line = strings.TrimSpace(line)
	if line == "" {
		return nil
	}

	var cmd *exec.Cmd
	// Путь к существующему исполняемому файлу (например AppImage) запускаем
	// напрямую, даже если в пути есть пробелы — шелл тут не нужен.
	if !needsShell(line) || isExecutableFile(line) {
		cmd = exec.Command(line)
	} else {
		cmd = exec.Command("sh", "-c", line)
	}

	if devNull, err := os.OpenFile(os.DevNull, os.O_RDWR, 0); err == nil {
		defer devNull.Close()
		cmd.Stdin = devNull
		cmd.Stdout = devNull
		cmd.Stderr = devNull
	}
	// Setsid: приложение не должно умереть вместе с терминалом лаунчера.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}

	if err := cmd.Start(); err != nil {
		return err
	}
	// Release вместо Wait: не копим зомби и не ждём завершения приложения
	// (иначе долгоживущий процесс держал бы лаунчер открытым).
	return cmd.Process.Release()
}

// isExecutableFile сообщает, что путь указывает на существующий исполняемый файл.
func isExecutableFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir() && info.Mode().Perm()&0o111 != 0
}
