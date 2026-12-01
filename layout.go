package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// ---------------------------------------------------------------------------
// Keyboard layout switch to US when the launcher opens.
//
// The layout lives in the window system, not in the application, so the launcher
// only asks for a switch. Backends are tried in order and the first suitable
// one is used:
//
//	1. GOLAUNCHER_LAYOUT_CMD — an arbitrary shell command (overrides everything);
//	2. mango — the mango Wayland compositor, IPC through `mmsg`;
//	3. sway  — the sway Wayland compositor, IPC through `swaymsg`;
//	4. X11   — `xkblayout-state` or `xkb-switch` (outside a Wayland session only).
//
// If no backend is found, the launcher works as before: silently and without
// switching the layout.
// ---------------------------------------------------------------------------

// layoutTimeout bounds the external utility call: a hung IPC must not hang the
// launcher startup.
const layoutTimeout = 2 * time.Second

// keyboardLayout is the active layout-switching backend.
type keyboardLayout struct {
	name string
	// current returns the name of the current layout, for example "English (US)".
	current func() (string, bool)
	// set switches to the layout with the given index (0-based).
	set func(index int) error
	// setName, when set, switches by name: more precise than iterating indexes.
	setName func(name string) error
}

// detectKeyboardLayout picks a backend for the current session.
func detectKeyboardLayout() *keyboardLayout {
	if cmd := strings.TrimSpace(os.Getenv("GOLAUNCHER_LAYOUT_CMD")); cmd != "" {
		return &keyboardLayout{
			name: "GOLAUNCHER_LAYOUT_CMD",
			set: func(int) error {
				_, err := runLayoutCmd("sh", "-c", cmd)
				return err
			},
		}
	}
	for _, detect := range []func() *keyboardLayout{detectMango, detectSway, detectX11} {
		if kl := detect(); kl != nil {
			return kl
		}
	}
	return nil
}

// mangoMmsg returns the path to mmsg when the launcher runs inside mango.
func mangoMmsg() string {
	if os.Getenv("MANGO_INSTANCE_SIGNATURE") == "" {
		return ""
	}
	bin, err := exec.LookPath("mmsg")
	if err != nil {
		return ""
	}
	return bin
}

// detectMango: mango 0.19+ supports `mmsg dispatch switch_keyboard_layout,<N>`,
// where N is the layout number starting at 1 (order comes from xkb_rules_layout).
func detectMango() *keyboardLayout {
	bin := mangoMmsg()
	if bin == "" {
		return nil
	}
	return &keyboardLayout{
		name: "mango",
		current: func() (string, bool) {
			out, err := runLayoutCmd(bin, "get", "keyboardlayout")
			if err != nil {
				return "", false
			}
			var res struct {
				Layout string `json:"layout"`
			}
			if json.Unmarshal([]byte(out), &res) != nil {
				return "", false
			}
			return res.Layout, res.Layout != ""
		},
		set: func(index int) error {
			_, err := runLayoutCmd(bin, "dispatch",
				"switch_keyboard_layout,"+strconv.Itoa(index+1))
			return err
		},
	}
}

// detectSway: sway supports `swaymsg input * xkb_switch_layout <index>`
// (the index is 0-based).
func detectSway() *keyboardLayout {
	if os.Getenv("SWAYSOCK") == "" {
		return nil
	}
	bin, err := exec.LookPath("swaymsg")
	if err != nil {
		return nil
	}
	return &keyboardLayout{
		name: "sway",
		current: func() (string, bool) {
			out, err := runLayoutCmd(bin, "-t", "get_inputs", "-r")
			if err != nil {
				return "", false
			}
			var inputs []struct {
				Type                string `json:"type"`
				XkbActiveLayoutName string `json:"xkb_active_layout_name"`
			}
			if json.Unmarshal([]byte(out), &inputs) != nil {
				return "", false
			}
			for _, in := range inputs {
				if in.Type == "keyboard" && in.XkbActiveLayoutName != "" {
					return in.XkbActiveLayoutName, true
				}
			}
			return "", false
		},
		set: func(index int) error {
			_, err := runLayoutCmd(bin, "input", "*", "xkb_switch_layout", strconv.Itoa(index))
			return err
		},
	}
}

// detectX11 only works in a real X11 session: in a Wayland session DISPLAY
// points to Xwayland and changing the X layout does not affect input.
func detectX11() *keyboardLayout {
	if os.Getenv("DISPLAY") == "" || os.Getenv("WAYLAND_DISPLAY") != "" ||
		os.Getenv("XDG_SESSION_TYPE") == "wayland" {
		return nil
	}
	if bin, err := exec.LookPath("xkblayout-state"); err == nil {
		return &keyboardLayout{
			name: "x11/xkblayout-state",
			current: func() (string, bool) {
				out, err := runLayoutCmd(bin, "print", "%s")
				return out, err == nil && out != ""
			},
			set: func(index int) error {
				_, err := runLayoutCmd(bin, "set", strconv.Itoa(index))
				return err
			},
		}
	}
	if bin, err := exec.LookPath("xkb-switch"); err == nil {
		return &keyboardLayout{
			name: "x11/xkb-switch",
			current: func() (string, bool) {
				out, err := runLayoutCmd(bin)
				return out, err == nil && out != ""
			},
			set: func(index int) error {
				names := x11LayoutNames()
				if index < 0 || index >= len(names) {
					return fmt.Errorf("no layout with index %d", index)
				}
				return setName(bin, names[index])
			},
			setName: func(name string) error { return setName(bin, name) },
		}
	}
	return nil
}

func setName(bin, name string) error {
	_, err := runLayoutCmd(bin, "-s", name)
	return err
}

// x11LayoutNames parses the layout list from `setxkbmap -query` ("us,ru" → ["us","ru"]).
func x11LayoutNames() []string {
	bin, err := exec.LookPath("setxkbmap")
	if err != nil {
		return nil
	}
	out, err := runLayoutCmd(bin, "-query")
	if err != nil {
		return nil
	}
	for _, line := range strings.Split(out, "\n") {
		key, val, ok := strings.Cut(line, ":")
		if !ok || strings.TrimSpace(key) != "layout" {
			continue
		}
		var names []string
		for _, n := range strings.Split(strings.TrimSpace(val), ",") {
			if n = strings.TrimSpace(n); n != "" {
				names = append(names, n)
			}
		}
		return names
	}
	return nil
}

func runLayoutCmd(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), layoutTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).Output()
	return strings.TrimSpace(string(out)), err
}

// looksEnglish reports that the layout is already English.
func looksEnglish(name string) bool {
	s := strings.ToLower(strings.TrimSpace(name))
	switch {
	case s == "":
		return false
	case s == "us" || s == "en" || s == "eng":
		return true
	case strings.HasPrefix(s, "english"), strings.Contains(s, "(us)"):
		return true
	}
	return false
}

// setupLayout detects a backend and switches the layout to targetIndex
// (0-based). It returns a function restoring the previous layout; nil means
// there is nothing to switch or no way to do it.
func setupLayout(enabled bool, targetIndex int, restore bool) func() {
	if !enabled || targetIndex < 0 {
		return nil
	}
	return switchLayout(detectKeyboardLayout(), targetIndex, restore)
}

// switchLayout is the testable part of setupLayout: the same algorithm for any
// backend.
func switchLayout(kl *keyboardLayout, targetIndex int, restore bool) func() {
	if kl == nil || targetIndex < 0 {
		return nil
	}

	prev, prevOK := kl.current()
	if prevOK && targetIndex == 0 && looksEnglish(prev) {
		return nil // already en_us: skip the extra IPC call and modifier reset
	}
	if err := kl.set(targetIndex); err != nil {
		return nil
	}
	if !restore || !prevOK {
		return nil
	}
	return func() { restoreLayout(kl, prev) }
}

// restoreLayout restores the layout with the given name: directly when the
// backend supports it, otherwise by iterating indexes (mango and sway use indexes).
func restoreLayout(kl *keyboardLayout, name string) {
	if kl.setName != nil {
		if err := kl.setName(name); err == nil {
			return
		}
	}
	for i := 0; i < 4; i++ {
		if err := kl.set(i); err != nil {
			return
		}
		if cur, ok := kl.current(); ok && cur == name {
			return
		}
	}
}
