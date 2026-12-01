package main

import (
	"os"
	"sort"
	"strings"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type tabMode int

const (
	tabNone tabMode = iota
	tabBin
	tabFlag
)

// flagResult is the result of reading a man page: either flags or an error text.
type flagResult struct {
	flags []string
	err   string
}

// binNamesMsg comes from the background command with the $PATH binary list.
type binNamesMsg struct {
	names []string
}

// flagsLoadedMsg comes from the background command that reads a man page.
type flagsLoadedMsg struct {
	cmd   string
	flags []string
	err   string
}

type model struct {
	all       []Entry
	filtered  []Entry
	binNames  []string
	binLower  []string // binNames in lowercase: Tab does not call ToLower on every keystroke
	binsReady bool     // the binary list has been loaded in the background
	filter    string
	cursor    int
	message   string

	quitAfterRun bool

	// navigated means the list was scrolled with the arrow keys (or Home/End/PgUp/PgDn)
	// since the last query change. Enter then launches exactly the highlighted entry,
	// without fuzzy substitution based on the typed text.
	navigated bool

	tabMode      tabMode
	tabCmd       string
	tabPrefix    string
	tabCands     []string
	tabIndex     int
	tabReplaceAt int

	// Man flag cache: man runs once per command and in the background.
	flagCache map[string]flagResult
	loading   map[string]bool
}

// initialModel prepares the model for the first frame: only .desktop entries,
// because they are needed immediately. The binary list is read in the background
// from Init: it is only needed for Tab and its scan (~1.3 ms) no longer delays the window.
// appendAppImages adds AppImages that have no .desktop entry yet
// (integrators such as Gear Lever do not create one immediately).
//
// A duplicate is detected in two ways: .desktop already launches this exact path,
// or .desktop launches an AppImage with the same application name. The second
// case matters when the integrated copy has a different file name: osu.appimage
// and osu!.appimage_2026_1117_0-lazer.appimage are one application with different paths.
func appendAppImages(entries []Entry) []Entry {
	known := make(map[string]struct{}, len(entries))
	for i := range entries {
		path, ok := appImagePathFromExec(entries[i].Exec)
		if !ok {
			continue
		}
		// A broken integration (deleted file) must not hide a working AppImage.
		if info, err := os.Stat(path); err != nil || info.IsDir() {
			continue
		}
		known[appIdentity(entries[i].Name)] = struct{}{}
		known[appIdentity(binNameOf(entries[i].Exec))] = struct{}{}
	}

	for _, img := range scanAppImages() {
		key := strings.ToLower(img.Path)
		dup := false
		for i := range entries {
			if strings.Contains(entries[i].lowerExec(), key) {
				dup = true
				break
			}
		}
		if !dup {
			if _, ok := known[appIdentity(img.Name)]; ok {
				dup = true
			}
		}
		if !dup {
			entries = append(entries, img)
		}
	}
	return entries
}

func initialModel() model {
	all := appendAppImages(scanDesktopFiles())
	return model{
		all:       all,
		filtered:  all,
		tabIndex:  -1,
		flagCache: make(map[string]flagResult),
		loading:   make(map[string]bool),
	}
}

func (m model) Init() tea.Cmd { return scanBinsCmd }

// scanBinsCmd collects Tab candidates: $PATH binaries and AppImage names.
func scanBinsCmd() tea.Msg {
	names := scanPathBinaries()
	for _, img := range scanAppImages() {
		names = append(names, img.Name)
	}
	sort.Strings(names)
	uniq := names[:0]
	for i, n := range names {
		if i > 0 && n == names[i-1] {
			continue
		}
		uniq = append(uniq, n)
	}
	return binNamesMsg{names: uniq}
}

func (m *model) setBinNames(names []string) {
	m.binNames = names
	m.binLower = make([]string, len(names))
	for i, n := range names {
		m.binLower[i] = strings.ToLower(n)
	}
	m.binsReady = true
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case binNamesMsg:
		m.setBinNames(msg.names)
		return m, nil
	case flagsLoadedMsg:
		m.applyFlags(msg)
		return m, nil
	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

func (m model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch key := msg.String(); key {
	case "ctrl+c", "esc":
		return m, tea.Quit
	case "up":
		m.navigated = true
		if m.cursor > 0 {
			m.cursor--
		}
	case "down":
		m.navigated = true
		if m.cursor < len(m.filtered)-1 {
			m.cursor++
		}
	case "pgup":
		m.navigated = true
		m.cursor -= 10
		if m.cursor < 0 {
			m.cursor = 0
		}
	case "pgdown":
		m.navigated = true
		m.cursor += 10
		if m.cursor >= len(m.filtered) {
			m.cursor = len(m.filtered) - 1
		}
		if m.cursor < 0 {
			m.cursor = 0
		}
	case "home":
		m.navigated = true
		m.cursor = 0
	case "end":
		m.navigated = true
		if len(m.filtered) > 0 {
			m.cursor = len(m.filtered) - 1
		}
	case "tab":
		return m, m.cycleTab()
	case "enter":
		m.run()
		if m.quitAfterRun {
			return m, tea.Quit
		}
		return m, nil
	case "backspace":
		if r := []rune(m.filter); len(r) > 0 {
			// By runes, not bytes: otherwise backspace breaks UTF-8 (Cyrillic).
			m.filter = string(r[:len(r)-1])
			m.refilter()
			m.resetTab()
		}
	default:
		if msg.Alt {
			break // do not insert a letter for alt+<key>
		}
		if msg.Paste && len(msg.Runes) > 0 {
			m.filter += string(msg.Runes)
			m.refilter()
			m.resetTab()
			break
		}
		if len(msg.Runes) == 1 && unicode.IsPrint(msg.Runes[0]) {
			m.filter += string(msg.Runes[0])
			m.refilter()
			m.resetTab()
		}
	}
	return m, nil
}

// refilter rebuilds the result list for the current query.
//
// While the query is empty the order is the original one (as in the .desktop
// directories). As soon as something is typed, results are ranked by match
// quality: exact match, then a match at the start of the name/binary, then at a
// word start, then a substring. Within one tier results are ordered by match
// position and the original order breaks ties.
func (m *model) refilter() {
	// The query changed — manual arrow-key selection no longer applies.
	m.navigated = false
	if m.filter == "" {
		m.filtered = m.all
		m.cursor = 0
		return
	}

	q := strings.ToLower(m.filter)
	hits := make([]matchHit, 0, 32)
	for i := range m.all {
		e := &m.all[i]
		name := e.lowerName()
		exec := e.lowerExec()
		if !strings.Contains(name, q) && !strings.Contains(exec, q) {
			continue
		}
		rank, pos := rankMatch(q, e)
		hits = append(hits, matchHit{entry: *e, rank: rank, pos: pos})
	}

	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].rank != hits[j].rank {
			return hits[i].rank > hits[j].rank
		}
		return hits[i].pos < hits[j].pos
	})

	out := make([]Entry, len(hits))
	for i := range hits {
		out[i] = hits[i].entry
	}
	m.filtered = out
	// The best match is always on top, so the cursor moves onto it.
	m.cursor = 0
}

func (m *model) ensureCaches() {
	if m.flagCache == nil {
		m.flagCache = make(map[string]flagResult)
	}
	if m.loading == nil {
		m.loading = make(map[string]bool)
	}
}

func (m *model) resetTab() {
	m.tabMode = tabNone
	m.tabCmd = ""
	m.tabPrefix = ""
	m.tabCands = nil
	m.tabIndex = -1
	m.tabReplaceAt = 0
}

func (m *model) cycleTab() tea.Cmd {
	if !strings.ContainsAny(m.filter, " \t") {
		m.cycleBin()
		return nil
	}
	return m.cycleFlag()
}

func (m *model) cycleBin() {
	if !m.binsReady {
		m.message = "the binary list is still loading…"
		return
	}
	if m.tabMode != tabBin {
		m.tabMode = tabBin
		m.tabPrefix = m.filter
		m.tabReplaceAt = 0
		lower := strings.ToLower(m.tabPrefix)
		m.tabCands = m.tabCands[:0]
		for i, name := range m.binNames {
			ln := ""
			if i < len(m.binLower) {
				ln = m.binLower[i]
			} else {
				ln = strings.ToLower(name)
			}
			if strings.HasPrefix(ln, lower) {
				m.tabCands = append(m.tabCands, name)
			}
		}
		m.tabIndex = -1
	}
	if len(m.tabCands) == 0 {
		return
	}
	m.tabIndex = (m.tabIndex + 1) % len(m.tabCands)
	m.filter = m.tabCands[m.tabIndex]
	m.refilter()
	// The substituted candidate also becomes the highlighted list entry.
	m.selectByBinName(m.filter)
}

// cycleFlag: flags come from man (the mandb index).
//
// The first Tab queues the man read and releases the UI immediately: man used to
// run directly in Update and froze the window for 20–200 ms. Repeated Tab while
// loading adds nothing, and with a warm cache it is instant.
func (m *model) cycleFlag() tea.Cmd {
	head, _ := splitHeadTail(m.filter)
	lastSpace := strings.LastIndexAny(m.filter, " \t")
	replaceAt := lastSpace + 1

	if m.tabMode != tabFlag || m.tabCmd != head {
		m.ensureCaches()
		m.tabMode = tabFlag
		m.tabCmd = head
		m.tabReplaceAt = replaceAt
		m.tabPrefix = strings.ToLower(m.filter[replaceAt:])
		m.tabIndex = -1
		m.tabCands = m.tabCands[:0]

		if !manAvailable() {
			m.message = "man/mandb not found. Try: " + head + " --help"
			return nil
		}

		if res, ok := m.flagCache[head]; ok {
			if res.err != "" {
				m.message = res.err
				return nil
			}
			m.buildFlagCands()
			if len(m.tabCands) == 0 {
				m.message = "no flags with prefix “" + m.tabPrefix + "” in the man page for " + head
				return nil
			}
			m.message = ""
			m.advanceFlag()
			return nil
		}

		if m.loading[head] {
			m.message = "loading flags from man for " + head + "…"
			return nil
		}
		m.loading[head] = true
		m.message = "loading flags from man for " + head + "…"
		return loadFlagsCmd(head)
	}

	if len(m.tabCands) > 0 {
		m.advanceFlag()
	}
	return nil
}

func loadFlagsCmd(head string) tea.Cmd {
	return func() tea.Msg {
		flags, ok := flagsFromMan(head)
		if !ok {
			return flagsLoadedMsg{
				cmd: head,
				err: "failed to read the man page for " + head +
					". Try: " + head + " --help",
			}
		}
		return flagsLoadedMsg{cmd: head, flags: flags}
	}
}

func (m *model) applyFlags(msg flagsLoadedMsg) {
	m.ensureCaches()
	delete(m.loading, msg.cmd)
	if msg.err != "" {
		m.flagCache[msg.cmd] = flagResult{err: msg.err}
	} else {
		m.flagCache[msg.cmd] = flagResult{flags: msg.flags}
	}

	// The user already typed another command — the cache is updated, the screen is left alone.
	if m.tabMode != tabFlag || m.tabCmd != msg.cmd {
		return
	}
	if msg.err != "" {
		m.message = msg.err
		m.tabCands = m.tabCands[:0]
		m.tabIndex = -1
		return
	}

	m.buildFlagCands()
	if len(m.tabCands) == 0 {
		m.message = "no flags with prefix “" + m.tabPrefix + "” in the man page for " + msg.cmd
		return
	}
	m.message = ""
	m.tabIndex = -1
	m.advanceFlag()
}

func (m *model) buildFlagCands() {
	res := m.flagCache[m.tabCmd]
	m.tabCands = m.tabCands[:0]
	for _, f := range res.flags {
		if strings.HasPrefix(strings.ToLower(f), m.tabPrefix) {
			m.tabCands = append(m.tabCands, f)
		}
	}
}

func (m *model) advanceFlag() {
	if len(m.tabCands) == 0 || m.tabReplaceAt > len(m.filter) {
		return
	}
	m.tabIndex = (m.tabIndex + 1) % len(m.tabCands)
	m.filter = m.filter[:m.tabReplaceAt] + m.tabCands[m.tabIndex]
	m.refilter()
	if m.tabCmd != "" {
		m.selectByBinName(m.tabCmd)
	}
}

// selectByBinName highlights the entry whose binary matches the name: after Tab
// the substituted candidate becomes the selected item, not just text.
func (m *model) selectByBinName(name string) bool {
	if name == "" || len(m.filtered) == 0 {
		return false
	}
	want := strings.ToLower(strings.TrimSpace(name))
	for i := range m.filtered {
		if m.filtered[i].lowerBin() == want {
			m.cursor = i
			return true
		}
	}
	return false
}

// selected returns the entry under the cursor.
func (m *model) selected() *Entry {
	if m.cursor < 0 || m.cursor >= len(m.filtered) {
		return nil
	}
	return &m.filtered[m.cursor]
}

// bareBinName reports that the line is only the program name matching the
// binary name of the entry (no arguments or flags).
func bareBinName(line string, e *Entry) bool {
	if strings.ContainsAny(line, " \t") {
		return false
	}
	return strings.EqualFold(line, binNameOf(e.Exec))
}

// target decides what Enter should launch.
//
// If the line is only the program name matching the binary name of the selected
// entry, the whole entry is launched — with its .desktop arguments (for example
// "firefox" → "firefox --new-window"). As soon as the line contains arguments
// or flags, exactly what was typed is launched.
func (m *model) target() (string, bool) {
	line := strings.TrimSpace(m.filter)
	sel := m.selected()

	// The list was scrolled with the arrows: launch exactly the highlighted item,
	// without substitutions based on the text. If nothing is highlighted, the typed line stays.
	if m.navigated {
		if sel != nil {
			if cmd := cleanExec(sel.Exec); cmd != "" {
				return cmd, true
			}
		}
		if line == "" {
			return "", false
		}
		return line, true
	}

	if sel != nil && (line == "" || bareBinName(line, sel)) {
		if cmd := cleanExec(sel.Exec); cmd != "" {
			return cmd, true
		}
	}
	if line == "" {
		return "", false
	}
	return line, true
}

func (m *model) run() {
	line, ok := m.target()
	if !ok {
		return
	}

	err := launch(line)
	if err == nil {
		m.quitAfterRun = true
		return
	}

	if isNotFound(err) {
		if !m.navigated {
			if e, ok := findClosestDesktop(line, m.all); ok {
				m.filter = cleanExec(e.Exec)
				m.refilter()
				m.resetTab()
				m.message = "not found in $PATH; substituted the closest match: " + e.Name +
					" (" + cleanExec(e.Exec) + "). Press Enter to run."
				return
			}
		}
		m.message = "not found in $PATH: " + line
		return
	}

	m.message = "error: " + err.Error()
}

var (
	titleStyle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("12"))
	cursorStyle = lipgloss.NewStyle().Background(lipgloss.Color("237")).Foreground(lipgloss.Color("15"))
	hintStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
)

func (m model) View() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("Application launcher"))
	b.WriteString("\n\n")
	b.WriteString("Search: " + m.filter + "█\n\n")

	const window = 15
	start := 0
	if m.cursor >= window {
		start = m.cursor - window + 1
	}
	end := start + window
	if end > len(m.filtered) {
		end = len(m.filtered)
	}
	if start > len(m.filtered) {
		start = len(m.filtered)
	}
	for i := start; i < end; i++ {
		e := m.filtered[i]
		line := e.Name
		if i == m.cursor {
			line = cursorStyle.Render("▶ " + line)
		} else {
			line = "  " + line
		}
		b.WriteString(line + "\n")
	}
	if len(m.filtered) == 0 && m.filter != "" {
		b.WriteString(hintStyle.Render("  nothing found") + "\n")
	}

	b.WriteString("\n")
	b.WriteString(hintStyle.Render("↑/↓ select · PgUp/PgDn · Home/End · Tab: binary/flag (man) · Enter run · Esc quit"))
	if m.message != "" {
		b.WriteString("\n\n" + m.message)
	}
	return b.String()
}
