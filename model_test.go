package main

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func key(s string) tea.KeyMsg {
	r := []rune(s)
	switch s {
	case "tab":
		return tea.KeyMsg{Type: tea.KeyTab}
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "backspace":
		return tea.KeyMsg{Type: tea.KeyBackspace}
	case "alt+x":
		return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x"), Alt: true}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: r}
}

func press(m model, keys ...string) model {
	for _, k := range keys {
		next, _ := m.Update(key(k))
		m = next.(model)
	}
	return m
}

func newTestModel() model {
	m := initialModel()
	m.flagCache = map[string]flagResult{}
	m.loading = map[string]bool{}
	return m
}

func TestTypingLatinAndCyrillic(t *testing.T) {
	m := press(newTestModel(), "т", "е", "с", "т")
	if m.filter != "тест" {
		t.Fatalf("filter = %q", m.filter)
	}
	m = press(m, "backspace")
	if m.filter != "тес" {
		t.Fatalf("после backspace filter = %q (ожидалось корректное усечение UTF-8)", m.filter)
	}
	m = press(m, "alt+x")
	if m.filter != "тес" {
		t.Fatalf("alt+x не должен вставлять символ, filter = %q", m.filter)
	}
}

func TestPaste(t *testing.T) {
	m := newTestModel()
	msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("firefox"), Paste: true}
	next, _ := m.Update(msg)
	m = next.(model)
	if m.filter != "firefox" {
		t.Fatalf("filter = %q", m.filter)
	}
}

func TestTabBinCompletesFromLoadedList(t *testing.T) {
	m := newTestModel()
	m.setBinNames([]string{"fc-list", "firefox", "fish"})
	m.filter = "fir"
	m.refilter()

	next, _ := m.Update(key("tab"))
	m = next.(model)
	if m.filter != "firefox" {
		t.Fatalf("filter = %q (ожидалось firefox)", m.filter)
	}
}

func TestTabBinBeforeListLoaded(t *testing.T) {
	m := newTestModel()
	m.filter = "fir"
	m.refilter()
	next, _ := m.Update(key("tab"))
	m = next.(model)
	if m.message == "" {
		t.Fatal("ожидалось сообщение о фоновой загрузке списка бинарей")
	}
}

func TestTabFlagUsesCache(t *testing.T) {
	m := newTestModel()
	m.setBinNames([]string{"firefox"})
	m.flagCache["firefox"] = flagResult{flags: []string{"--help", "--version"}}
	m.filter = "firefox -"

	next, _ := m.Update(key("tab"))
	m = next.(model)
	if m.filter != "firefox --help" {
		t.Fatalf("filter = %q (ожидалось firefox --help)", m.filter)
	}
	next, _ = m.Update(key("tab"))
	m = next.(model)
	if m.filter != "firefox --version" {
		t.Fatalf("filter = %q (ожидалось firefox --version)", m.filter)
	}
}

// TestTabFlagIsAsync проверяет, что первое нажатие Tab не вызывает man в Update,
// а возвращает команду для фоновой загрузки.
func TestTabFlagIsAsync(t *testing.T) {
	m := newTestModel()
	m.filter = "firefox -"
	next, cmd := m.Update(key("tab"))
	m = next.(model)
	if cmd == nil {
		t.Fatal("ожидалась фоновая команда чтения man")
	}
	if m.filter != "firefox -" {
		t.Fatalf("filter не должен меняться до прихода флагов, получено %q", m.filter)
	}

	// Приход флагов: подставляется первый кандидат.
	m.applyFlags(flagsLoadedMsg{cmd: "firefox", flags: []string{"--help"}})
	if m.filter != "firefox --help" {
		t.Fatalf("filter = %q", m.filter)
	}
}

func TestStaleFlagsDoNotTouchInput(t *testing.T) {
	m := newTestModel()
	m.filter = "firefox -"
	next, _ := m.Update(key("tab"))
	m = next.(model)

	// Пользователь уже набрал другую команду.
	m.filter = "kitty -"
	m.resetTab()
	m.applyFlags(flagsLoadedMsg{cmd: "firefox", flags: []string{"--help"}})
	if m.filter != "kitty -" {
		t.Fatalf("устаревшие флаги переписали ввод: %q", m.filter)
	}
	if _, ok := m.flagCache["firefox"]; !ok {
		t.Fatal("флаги должны попасть в кеш, даже если не применены")
	}
}

func TestLaunchNotFound(t *testing.T) {
	err := launch("definitely-not-a-real-binary-xyz")
	if err == nil || !isNotFound(err) {
		t.Fatalf("ожидалась ошибка not found, получено %v", err)
	}
}

func TestNeedsShell(t *testing.T) {
	if needsShell("firefox") {
		t.Fatal("простая команда не требует шелла")
	}
	if !needsShell("mpv --script=a.lua file.mkv | cat") {
		t.Fatal("пайп требует шелла")
	}
}

func TestLooksEnglish(t *testing.T) {
	en := []string{"us", "English", "English (US)", "en"}
	ru := []string{"Russian", "ru", "Russian (Win)", ""}
	for _, s := range en {
		if !looksEnglish(s) {
			t.Errorf("looksEnglish(%q) = false", s)
		}
	}
	for _, s := range ru {
		if looksEnglish(s) {
			t.Errorf("looksEnglish(%q) = true", s)
		}
	}
}

func TestSetupLayoutDisabled(t *testing.T) {
	if fn := setupLayout(false, 0, false); fn != nil {
		t.Fatal("при enabled=false переключать раскладку нельзя")
	}
}

// fakeLayout — бэкенд раскладки в памяти для проверки логики переключения.
type fakeLayout struct {
	layouts []string
	idx     int
	sets    int
}

func (f *fakeLayout) backend() *keyboardLayout {
	return &keyboardLayout{
		name: "fake",
		current: func() (string, bool) {
			return f.layouts[f.idx], true
		},
		set: func(i int) error {
			f.sets++
			if i >= 0 && i < len(f.layouts) {
				f.idx = i
			}
			return nil
		},
	}
}

func TestSwitchLayoutFromRussian(t *testing.T) {
	f := &fakeLayout{layouts: []string{"English (US)", "Russian"}, idx: 1}
	restore := switchLayout(f.backend(), 0, true)
	if f.idx != 0 {
		t.Fatalf("раскладка не переключилась на en: %v", f.layouts[f.idx])
	}
	if restore == nil {
		t.Fatal("ожидалась функция восстановления")
	}
	restore()
	if f.idx != 1 {
		t.Fatalf("раскладка не восстановлена: %v", f.layouts[f.idx])
	}
}

func TestSwitchLayoutAlreadyEnglish(t *testing.T) {
	f := &fakeLayout{layouts: []string{"English (US)", "Russian"}, idx: 0}
	if restore := switchLayout(f.backend(), 0, true); restore != nil {
		t.Fatal("восстанавливать нечего: раскладка уже en")
	}
	if f.sets != 0 {
		t.Fatalf("лишний вызов set: %d", f.sets)
	}
}

func TestSwitchLayoutNoRestore(t *testing.T) {
	f := &fakeLayout{layouts: []string{"English (US)", "Russian"}, idx: 1}
	if restore := switchLayout(f.backend(), 0, false); restore != nil {
		t.Fatal("без флага -restore-layout восстанавливать раскладку нельзя")
	}
	if f.idx != 0 {
		t.Fatal("раскладка должна быть переключена")
	}
}

// makeEntries собирает записи для проверки сортировки выдачи.
func makeEntries(names ...[2]string) []Entry {
	out := make([]Entry, 0, len(names))
	for _, n := range names {
		e := Entry{Name: n[0], Exec: n[1]}
		e.prepare()
		out = append(out, e)
	}
	return out
}

func filteredNames(m model) []string {
	out := make([]string, len(m.filtered))
	for i, e := range m.filtered {
		out[i] = e.Name
	}
	return out
}

func TestSortByMatchKind(t *testing.T) {
	m := newTestModel()
	m.all = makeEntries(
		[2]string{"VS Code", "vscodium"},
		[2]string{"Codeblocks", "codeblocks"},
		[2]string{"Code", "code"},
	)
	m.filter = "code"
	m.refilter()

	want := []string{"Code", "Codeblocks", "VS Code"}
	got := filteredNames(m)
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("порядок = %v, ожидался %v", got, want)
	}
}

func TestSortWordStartBeatsContains(t *testing.T) {
	m := newTestModel()
	m.all = makeEntries(
		[2]string{"XTerm", "xterm"},
		[2]string{"File Manager", "thunar"},
		[2]string{"Terminal", "kitty"},
	)
	m.filter = "term"
	m.refilter()

	want := []string{"Terminal", "XTerm"}
	got := filteredNames(m)
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("порядок = %v, ожидался %v", got, want)
	}

	m.filter = "manager"
	m.refilter()
	if got := filteredNames(m); len(got) != 1 || got[0] != "File Manager" {
		t.Fatalf("порядок = %v", got)
	}
}

func TestSortExactBeatsPrefix(t *testing.T) {
	m := newTestModel()
	m.all = makeEntries(
		[2]string{"Terminal Emulator", "kitty"},
		[2]string{"Terminal", "kitty2"},
	)
	m.filter = "terminal"
	m.refilter()

	got := filteredNames(m)
	if len(got) != 2 || got[0] != "Terminal" {
		t.Fatalf("порядок = %v, ожидался Terminal первым", got)
	}
}

func TestSortExecOnlyMatchGoesLast(t *testing.T) {
	m := newTestModel()
	m.all = makeEntries(
		[2]string{"Zed", "env FOO=1 zed"},
		[2]string{"Files", "foo"},
	)
	m.filter = "foo"
	m.refilter()

	got := filteredNames(m)
	if len(got) != 2 || got[0] != "Files" || got[1] != "Zed" {
		t.Fatalf("порядок = %v, ожидались Files, Zed", got)
	}
}

func TestEmptyFilterKeepsOriginalOrder(t *testing.T) {
	m := newTestModel()
	m.all = makeEntries(
		[2]string{"Zzz", "zzz"},
		[2]string{"Aaa", "aaa"},
	)
	m.filter = ""
	m.refilter()

	if got := filteredNames(m); got[0] != "Zzz" || got[1] != "Aaa" {
		t.Fatalf("порядок без запроса изменён: %v", got)
	}
	if m.cursor != 0 {
		t.Fatalf("cursor = %d", m.cursor)
	}
}

func TestCursorResetsToBestMatch(t *testing.T) {
	m := newTestModel()
	m.all = makeEntries(
		[2]string{"Terminal", "kitty"},
		[2]string{"XTerm", "xterm"},
	)
	m.filter = "term"
	m.refilter()
	m.cursor = 1

	m = press(m, "i") // «termi» — запрос изменился
	if m.cursor != 0 {
		t.Fatalf("cursor = %d, ожидался 0 (лучшее совпадение сверху)", m.cursor)
	}
	if len(m.filtered) == 0 || m.filtered[0].Name != "Terminal" {
		t.Fatalf("первым должен быть Terminal, получено %v", filteredNames(m))
	}
}

func TestRankMatchKinds(t *testing.T) {
	cases := []struct {
		query string
		name  string
		exec  string
		want  int
	}{
		{"code", "Code", "code", rankExact},
		{"code", "Codeblocks", "codeblocks", rankPrefix},
		{"code", "VS Code", "code", rankExact}, // полное совпадение по бинарю
		{"code", "VS Code", "vscodium", rankWordStart},
		{"term", "File Terminal", "x", rankWordStart},
		{"term", "XTerm", "xterm", rankContains},
	}
	for _, c := range cases {
		e := Entry{Name: c.name, Exec: c.exec}
		e.prepare()
		if got, _ := rankMatch(c.query, &e); got != c.want {
			t.Errorf("rankMatch(%q, %q/%q) = %d, ожидался %d", c.query, c.name, c.exec, got, c.want)
		}
	}
}

func TestTabBinSelectsMatchingEntry(t *testing.T) {
	m := newTestModel()
	m.setBinNames([]string{"code", "code-insiders"})
	m.all = makeEntries(
		[2]string{"Code", "code-insiders"},          // имя совпадает с запросом → выше в списке
		[2]string{"VS Code", "code --unity-launch"}, // бинарь = кандидат Tab
	)
	m.filtered = m.all
	m.filter = "cod"
	m.refilter()

	next, _ := m.Update(key("tab"))
	m = next.(model)

	if m.filter != "code" {
		t.Fatalf("filter = %q, ожидался code", m.filter)
	}
	if len(m.filtered) == 0 || m.filtered[m.cursor].Name != "VS Code" {
		t.Fatalf("выделен %q, ожидался VS Code", m.filtered[m.cursor].Name)
	}
	cmd, ok := m.target()
	if !ok || cmd != "code --unity-launch" {
		t.Fatalf("target = %q, ожидался запуск записи VS Code", cmd)
	}
}

func TestTabBinWithoutEntryKeepsText(t *testing.T) {
	m := newTestModel()
	m.setBinNames([]string{"zzz-note"})
	m.all = makeEntries([2]string{"Firefox", "firefox"})
	m.filtered = m.all
	m.filter = "zzz"
	m.refilter()

	next, _ := m.Update(key("tab"))
	m = next.(model)

	if m.filter != "zzz-note" {
		t.Fatalf("filter = %q", m.filter)
	}
	cmd, ok := m.target()
	if !ok || cmd != "zzz-note" {
		t.Fatalf("target = %q, ожидался запуск введённого текста", cmd)
	}
}

func TestEnterRunsSelectedEntryWhenBareName(t *testing.T) {
	m := newTestModel()
	m.all = makeEntries([2]string{"Firefox", "firefox --new-window %u"})
	m.filtered = m.all
	m.filter = "firefox"
	m.refilter()

	cmd, ok := m.target()
	if !ok || cmd != "firefox --new-window" {
		t.Fatalf("target = %q, ожидался запуск записи с аргументами", cmd)
	}
}

func TestEnterRunsTypedFlags(t *testing.T) {
	m := newTestModel()
	m.all = makeEntries([2]string{"Firefox", "firefox --new-window %u"})
	m.filtered = m.all
	m.flagCache["firefox"] = flagResult{flags: []string{"--help"}}
	m.filter = "firefox -"

	next, _ := m.Update(key("tab"))
	m = next.(model)
	if m.filter != "firefox --help" {
		t.Fatalf("filter = %q", m.filter)
	}
	cmd, ok := m.target()
	if !ok || cmd != "firefox --help" {
		t.Fatalf("target = %q, ожидался введённый текст с флагом", cmd)
	}
}

func TestEmptyFilterRunsSelectedEntry(t *testing.T) {
	m := newTestModel()
	m.all = makeEntries(
		[2]string{"Firefox", "firefox --new-window %u"},
		[2]string{"Files", "nautilus"},
	)
	m.filtered = m.all
	m.filter = ""
	m.refilter()

	next, _ := m.Update(key("down"))
	m = next.(model)
	cmd, ok := m.target()
	if !ok || cmd != "nautilus" {
		t.Fatalf("target = %q, ожидался nautilus", cmd)
	}
}

func TestEnterOnEmptyListDoesNothing(t *testing.T) {
	m := newTestModel()
	m.all = nil
	m.filtered = nil
	m.filter = ""
	m.refilter()
	if _, ok := m.target(); ok {
		t.Fatal("при пустом списке запускать нечего")
	}
}

func navModel() model {
	m := newTestModel()
	m.all = makeEntries(
		[2]string{"Firefox", "firefox %u"},
		[2]string{"Files", "nautilus"},
	)
	m.filtered = m.all
	m.filter = "f"
	m.refilter()
	return m
}

func TestNavigateThenEnterUsesSelectedEntry(t *testing.T) {
	m := press(navModel(), "down")
	if !m.navigated {
		t.Fatal("нажатие стрелки должно помечать ручной выбор")
	}
	if got := m.filtered[m.cursor].Name; got != "Files" {
		t.Fatalf("выделено %q, ожидался Files", got)
	}
	cmd, ok := m.target()
	if !ok || cmd != "nautilus" {
		t.Fatalf("target = %q, ожидался nautilus (выделенный пункт)", cmd)
	}
}

func TestTypingResetsManualSelection(t *testing.T) {
	m := press(navModel(), "down")
	m = press(m, "i")
	if m.navigated {
		t.Fatal("ввод должен сбрасывать ручной выбор")
	}
	if cmd, _ := m.target(); cmd != "fi" {
		t.Fatalf("target = %q, ожидался введённый текст fi", cmd)
	}
}

func TestTabResetsManualSelection(t *testing.T) {
	m := press(navModel(), "down")
	m.setBinNames([]string{"fish"})
	m.filter = "fi"
	m.refilter()
	m = press(m, "down")
	m = press(m, "tab")
	if m.navigated {
		t.Fatal("Tab меняет запрос и должен сбрасывать ручной выбор")
	}
}

func TestNavigationWithoutSelectionFallsBackToText(t *testing.T) {
	m := newTestModel()
	m.all = makeEntries([2]string{"Firefox", "firefox"})
	m.filtered = m.all
	m.filter = "zzz"
	m.refilter()
	m = press(m, "down")
	if !m.navigated {
		t.Fatal("ожидался ручной выбор")
	}
	cmd, ok := m.target()
	if !ok || cmd != "zzz" {
		t.Fatalf("target = %q, ожидался введённый текст", cmd)
	}
}

func TestNoClosestSubstitutionAfterNavigation(t *testing.T) {
	m := newTestModel()
	m.all = makeEntries([2]string{"Firefox", "firefox"})
	m.filtered = m.all
	m.filter = "zzz-nope"
	m.refilter()
	m = press(m, "down")

	m.run()
	if m.quitAfterRun {
		t.Fatal("нечего запускать — выход не нужен")
	}
	if m.filter != "zzz-nope" {
		t.Fatalf("после листания подстановка не должна выполняться, filter = %q", m.filter)
	}
	if !strings.Contains(m.message, "не найдено") {
		t.Fatalf("message = %q", m.message)
	}
}
