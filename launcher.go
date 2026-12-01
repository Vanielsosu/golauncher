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

// sanitizeExec removes Flatpak file-forwarding markers from the command; they
// only make sense when a file manager expands a .desktop file:
//
//	flatpak run … --file-forwarding org.foo.Bar @@u %U @@  →  flatpak run … org.foo.Bar
//
// Without this, running the Exec from .desktop directly would fail on the
// "@@u"/"@@" arguments. Commands that are not flatpak invocations are untouched.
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

// isNotFound reports that a launch error means "command not found in $PATH".
func isNotFound(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, exec.ErrNotFound) {
		return true
	}
	// The text differs between platforms and shells.
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "executable file not found") ||
		strings.Contains(s, "not found in $path") ||
		strings.Contains(s, "no such file or directory")
}

// needsShell reports whether the line has to be passed to a shell (redirects,
// pipes, quotes and so on). The check is cheap and runs once per launch.
func needsShell(line string) bool {
	return strings.ContainsAny(line, " \t|&;<>()$`\"'")
}

// launch starts a command line without waiting for it to finish.
//
// This used to be a select with a 300 ms timer, so Enter closed the launcher
// only 300 ms after the actual launch. The wait was pointless: the only useful
// error is "command not found", and cmd.Start() returns it
// immediately.
func launch(line string) error {
	line = strings.TrimSpace(line)
	if line == "" {
		return nil
	}

	var cmd *exec.Cmd
	// A path to an existing executable file (an AppImage, for example) is executed
	// directly even if the path contains spaces: no shell is needed here.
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
	// Setsid: the application must not die together with the launcher terminal.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}

	if err := cmd.Start(); err != nil {
		return err
	}
	// Release instead of Wait: no zombies and no waiting for the application
	// (a long-lived process would otherwise keep the launcher open).
	return cmd.Process.Release()
}

// isExecutableFile reports whether the path points to an existing executable file.
func isExecutableFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir() && info.Mode().Perm()&0o111 != 0
}
