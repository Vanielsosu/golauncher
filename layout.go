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
// Переключение раскладки клавиатуры на US при открытии лаунчера.
//
// Раскладка живёт не в приложении, а в оконной системе, поэтому лаунчер только
// просит её переключить. Бэкенды пробуются по порядку, первый подходящий
// используется:
//
//	1. GOLAUNCHER_LAYOUT_CMD — произвольная shell-команда (переопределяет всё);
//	2. mango — Wayland-композитор mango, IPC через `mmsg`;
//	3. sway  — Wayland-композитор sway, IPC через `swaymsg`;
//	4. X11   — `xkblayout-state` или `xkb-switch` (только вне Wayland-сессии).
//
// Если ни один бэкенд не найден, лаунчер работает как раньше: молча и без
// переключения раскладки.
// ---------------------------------------------------------------------------

// layoutTimeout ограничивает вызов внешней утилиты: зависший IPC не должен
// подвешивать запуск лаунчера.
const layoutTimeout = 2 * time.Second

// keyboardLayout — активный бэкенд переключения раскладки.
type keyboardLayout struct {
	name string
	// current возвращает имя текущей раскладки, например "English (US)".
	current func() (string, bool)
	// set переключает на раскладку с индексом index (0-based).
	set func(index int) error
	// setName, если задан, переключает по имени: точнее, чем перебор индексов.
	setName func(name string) error
}

// detectKeyboardLayout подбирает бэкенд под текущую сессию.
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

// mangoMmsg возвращает путь к mmsg, если лаунчер запущен внутри mango.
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

// detectMango: mango 0.19+ умеет `mmsg dispatch switch_keyboard_layout,<N>`,
// где N — номер раскладки начиная с 1 (порядок задан в xkb_rules_layout).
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

// detectSway: sway поддерживает `swaymsg input * xkb_switch_layout <index>`
// (индекс 0-based).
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

// detectX11 работает только в настоящей X11-сессии: в Wayland-сессии DISPLAY
// указывает на Xwayland, и смена X-раскладки на ввод не влияет.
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
					return fmt.Errorf("нет раскладки с индексом %d", index)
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

// x11LayoutNames парсит список раскладок из `setxkbmap -query` ("us,ru" → ["us","ru"]).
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

// looksEnglish сообщает, что раскладка уже английская.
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

// setupLayout определяет бэкенд и переключает раскладку на targetIndex
// (0-based). Возвращает функцию восстановления прежней раскладки; nil —
// переключать нечего/нечем.
func setupLayout(enabled bool, targetIndex int, restore bool) func() {
	if !enabled || targetIndex < 0 {
		return nil
	}
	return switchLayout(detectKeyboardLayout(), targetIndex, restore)
}

// switchLayout — тестируемая часть setupLayout: тот же алгоритм для любого
// бэкенда.
func switchLayout(kl *keyboardLayout, targetIndex int, restore bool) func() {
	if kl == nil || targetIndex < 0 {
		return nil
	}

	prev, prevOK := kl.current()
	if prevOK && targetIndex == 0 && looksEnglish(prev) {
		return nil // уже en_us — лишний IPC и сброс модификаторов не нужны
	}
	if err := kl.set(targetIndex); err != nil {
		return nil
	}
	if !restore || !prevOK {
		return nil
	}
	return func() { restoreLayout(kl, prev) }
}

// restoreLayout возвращает раскладку с прежним именем: напрямую, если бэкенд
// это умеет, иначе перебором индексов (у mango и sway выбор идёт по индексу).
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
