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

// flagResult — результат чтения man-страницы: либо флаги, либо текст ошибки.
type flagResult struct {
	flags []string
	err   string
}

// binNamesMsg приходит из фоновой команды со списком бинарей $PATH.
type binNamesMsg struct {
	names []string
}

// flagsLoadedMsg приходит из фоновой команды, читающей man-страницу.
type flagsLoadedMsg struct {
	cmd   string
	flags []string
	err   string
}

type model struct {
	all       []Entry
	filtered  []Entry
	binNames  []string
	binLower  []string // binNames в нижнем регистре: Tab не вызывает ToLower на каждый ввод
	binsReady bool     // список бинарей уже загружен фоном
	filter    string
	cursor    int
	message   string

	quitAfterRun bool

	// navigated — список листали стрелками (или Home/End/PgUp/PgDn) после
	// последнего изменения запроса. Тогда Enter запускает ровно выделенный
	// пункт, без «подбора» по введённому тексту.
	navigated bool

	tabMode      tabMode
	tabCmd       string
	tabPrefix    string
	tabCands     []string
	tabIndex     int
	tabReplaceAt int

	// Кеш флагов из man: man вызывается один раз на команду и в фоне.
	flagCache map[string]flagResult
	loading   map[string]bool
}

// initialModel готовит модель к первому кадру: только .desktop (они нужны
// сразу). Список бинарей читается фоном из Init — он нужен лишь на Tab,
// и его сканирование (~1.3 мс) больше не задерживает появление окна.
// appendAppImages добавляет AppImage, для которых ещё нет .desktop-записи
// (интеграторы вроде Gear Lever создают её не сразу).
//
// Дубликат определяется двумя способами: .desktop уже запускает этот же путь,
// либо .desktop запускает AppImage с тем же именем приложения. Второй случай
// нужен, когда интегрированная копия называется иначе: osu.appimage и
// osu!.appimage_2026_1117_0-lazer.appimage — одно приложение, а пути разные.
func appendAppImages(entries []Entry) []Entry {
	known := make(map[string]struct{}, len(entries))
	for i := range entries {
		path, ok := appImagePathFromExec(entries[i].Exec)
		if !ok {
			continue
		}
		// Сломанная интеграция (файл удалён) не должна скрывать рабочий AppImage.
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

// scanBinsCmd собирает кандидатов для Tab: бинари из $PATH и имена AppImage.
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
			// По рунам, а не по байтам: иначе backspace ломает UTF-8 (кириллицу).
			m.filter = string(r[:len(r)-1])
			m.refilter()
			m.resetTab()
		}
	default:
		if msg.Alt {
			break // не вставляем букву от alt+<клавиша>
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

// refilter пересобирает выдачу под текущий запрос.
//
// Пока запрос пуст, порядок исходный (как в .desktop-каталогах). Как только
// что-то введено, выдача сортируется по качеству совпадения: точное совпадение,
// затем совпадение с начала названия/бинаря, затем с начала слова, затем
// вхождение в середину. Внутри одного яруса — по позиции совпадения, при
// равенстве сохраняется исходный порядок.
func (m *model) refilter() {
	// Запрос изменился — ручной выбор стрелками больше не действует.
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
	// Лучшее совпадение всегда сверху — курсор встаёт на него.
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
		m.message = "список бинарей ещё загружается…"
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
	// Подставленный кандидат становится ещё и выделенным пунктом списка.
	m.selectByBinName(m.filter)
}

// cycleFlag: флаги берутся из man (mandb-индекс).
//
// Первое нажатие Tab ставит чтение man в очередь и сразу отпускает UI: раньше
// man вызывался прямо в Update, и окно замирало на 20–200 мс. Повторный Tab
// во время загрузки ничего не добавляет, а при готовом кеше работает мгновенно.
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
			m.message = "man/mandb не найден. Попробуйте: " + head + " --help"
			return nil
		}

		if res, ok := m.flagCache[head]; ok {
			if res.err != "" {
				m.message = res.err
				return nil
			}
			m.buildFlagCands()
			if len(m.tabCands) == 0 {
				m.message = "в man для " + head + " не найдено флагов по префиксу «" + m.tabPrefix + "»"
				return nil
			}
			m.message = ""
			m.advanceFlag()
			return nil
		}

		if m.loading[head] {
			m.message = "загружаю флаги из man для " + head + "…"
			return nil
		}
		m.loading[head] = true
		m.message = "загружаю флаги из man для " + head + "…"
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
				err: "не удалось получить man-страницу для " + head +
					". Попробуйте: " + head + " --help",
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

	// Пользователь уже набрал другую команду — кеш пополнили, экран не трогаем.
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
		m.message = "в man для " + msg.cmd + " не найдено флагов по префиксу «" + m.tabPrefix + "»"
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

// selectByBinName выделяет запись, чей бинарь совпадает с именем: после Tab
// подставленный кандидат становится выбранным пунктом, а не просто текстом.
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

// selected возвращает запись под курсором.
func (m *model) selected() *Entry {
	if m.cursor < 0 || m.cursor >= len(m.filtered) {
		return nil
	}
	return &m.filtered[m.cursor]
}

// bareBinName сообщает, что строка — только имя программы, совпадающее
// с бинарём записи (без аргументов и флагов).
func bareBinName(line string, e *Entry) bool {
	if strings.ContainsAny(line, " \t") {
		return false
	}
	return strings.EqualFold(line, binNameOf(e.Exec))
}

// target решает, что запускать по Enter.
//
// Если в строке только имя программы, совпадающее с бинарём выделенного
// пункта, запускается запись целиком — с аргументами из .desktop (например,
// "firefox" → "firefox --new-window"). Как только в строке появляются
// аргументы или флаги, запускается ровно введённое.
func (m *model) target() (string, bool) {
	line := strings.TrimSpace(m.filter)
	sel := m.selected()

	// Список листали стрелками: запускаем ровно то, что выделено, без
	// подстановок по тексту. Если выделить нечего — остаётся введённая строка.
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
				m.message = "не найдено в $PATH; подставлено ближайшее: " + e.Name +
					" (" + cleanExec(e.Exec) + "). Enter — запустить."
				return
			}
		}
		m.message = "не найдено в $PATH: " + line
		return
	}

	m.message = "ошибка: " + err.Error()
}

var (
	titleStyle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("12"))
	cursorStyle = lipgloss.NewStyle().Background(lipgloss.Color("237")).Foreground(lipgloss.Color("15"))
	hintStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
)

func (m model) View() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("Лаунчер приложений"))
	b.WriteString("\n\n")
	b.WriteString("Поиск: " + m.filter + "█\n\n")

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
		b.WriteString(hintStyle.Render("  ничего не найдено") + "\n")
	}

	b.WriteString("\n")
	b.WriteString(hintStyle.Render("↑/↓ выбор · PgUp/PgDn · Home/End · Tab: бинарь/флаг(man) · Enter запуск · Esc выход"))
	if m.message != "" {
		b.WriteString("\n\n" + m.message)
	}
	return b.String()
}
