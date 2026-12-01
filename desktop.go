package main

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

type Entry struct {
	Name string
	Exec string
	Path string

	// Предвычисленные ключи поиска: заполняются при сканировании, чтобы не
	// вызывать strings.ToLower на каждую запись при каждом нажатии клавиши.
	nameLower string
	execLower string
	binLower  string
}

// prepare заполняет поисковые ключи записи.
func (e *Entry) prepare() {
	e.nameLower = strings.ToLower(e.Name)
	e.execLower = strings.ToLower(e.Exec)
	e.binLower = strings.ToLower(binNameOf(e.Exec))
}

// binNameOf возвращает имя исполняемого файла из строки Exec. Для Flatpak это
// идентификатор приложения: "flatpak run org.gnome.baobab" → "org.gnome.baobab",
// чтобы поиск, Tab и Enter работали по имени приложения, а не по "flatpak".
func binNameOf(execLine string) string {
	cmd := cleanExec(execLine)
	fields := strings.Fields(cmd)
	if len(fields) > 2 && filepath.Base(fields[0]) == "flatpak" && fields[1] == "run" {
		for i := len(fields) - 1; i >= 2; i-- {
			if !strings.HasPrefix(fields[i], "-") {
				return fields[i]
			}
		}
	}
	head, _ := splitHeadTail(cmd)
	base := filepath.Base(head)
	// У AppImage «бинарь» — имя файла без суффикса, чтобы Tab и Enter
	// работали по имени приложения: myapp.appimage → myapp.
	if strings.HasSuffix(strings.ToLower(base), ".appimage") {
		base = base[:len(base)-len(".appimage")]
	}
	return base
}

// Геттеры на случай записи, собранной не через parseDesktopFile (тесты,
// ручное создание): ключи досчитываются лениво и один раз.

func (e *Entry) lowerName() string {
	if e.nameLower == "" && e.Name != "" {
		e.nameLower = strings.ToLower(e.Name)
	}
	return e.nameLower
}

func (e *Entry) lowerExec() string {
	if e.execLower == "" && e.Exec != "" {
		e.execLower = strings.ToLower(e.Exec)
	}
	return e.execLower
}

func (e *Entry) lowerBin() string {
	if e.binLower == "" && e.Exec != "" {
		e.binLower = strings.ToLower(binNameOf(e.Exec))
	}
	return e.binLower
}

// desktopDirs возвращает каталоги с .desktop-файлами в порядке приоритета:
// пользовательские, затем из XDG_DATA_DIRS, затем экспорт Flatpak.
func desktopDirs() []string {
	var dirs []string
	seen := make(map[string]struct{}, 8)
	add := func(dir string) {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			return
		}
		dir = filepath.Clean(dir)
		if _, ok := seen[dir]; ok {
			return
		}
		seen[dir] = struct{}{}
		dirs = append(dirs, dir)
	}

	home, _ := os.UserHomeDir()
	dataHome := os.Getenv("XDG_DATA_HOME")
	if dataHome == "" && home != "" {
		dataHome = filepath.Join(home, ".local", "share")
	}
	if dataHome != "" {
		add(filepath.Join(dataHome, "applications"))
	}

	dataDirs := filepath.SplitList(os.Getenv("XDG_DATA_DIRS"))
	if len(dataDirs) == 0 {
		dataDirs = []string{"/usr/local/share", "/usr/share"}
	}
	for _, dir := range dataDirs {
		add(filepath.Join(dir, "applications"))
	}

	// Flatpak: системный и пользовательский экспорт приложений.
	add("/var/lib/flatpak/exports/share/applications")
	if home != "" {
		add(filepath.Join(home, ".local", "share", "flatpak", "exports", "share", "applications"))
	}

	// Snap и Nix (если установлены).
	add("/var/lib/snapd/desktop/applications")
	if home != "" {
		add(filepath.Join(home, ".nix-profile", "share", "applications"))
	}
	add("/nix/var/nix/profiles/default/share/applications")

	// Классические пути — на случай нестандартного окружения.
	if home != "" {
		add(filepath.Join(home, ".local", "share", "applications"))
	}
	add("/usr/local/share/applications")
	add("/usr/share/applications")
	return dirs
}

func scanDesktopFiles() []Entry {
	dirs := desktopDirs()

	// Один getdents на каталог вместо filepath.Glob, который добавляет ещё и
	// сопоставление с шаблоном для каждого имени.
	var paths []string
	for _, dir := range dirs {
		f, err := os.Open(dir)
		if err != nil {
			continue
		}
		des, _ := f.ReadDir(-1) // без сортировки: порядок здесь не нужен
		f.Close()
		for _, de := range des {
			if de.IsDir() || !strings.HasSuffix(de.Name(), ".desktop") {
				continue
			}
			paths = append(paths, filepath.Join(dir, de.Name()))
		}
	}
	if len(paths) == 0 {
		return nil
	}

	// Разбор .desktop-файлов параллельно: каждый файл — отдельное открытие и
	// чтение, они независимы. Порядок результатов сохраняется.
	entries := make([]Entry, len(paths))
	ok := make([]bool, len(paths))

	workers := runtime.NumCPU()
	if workers > 8 {
		workers = 8
	}
	if workers > len(paths) {
		workers = len(paths)
	}

	idx := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range idx {
				entries[i], ok[i] = parseDesktopFile(paths[i])
			}
		}()
	}
	for i := range paths {
		idx <- i
	}
	close(idx)
	wg.Wait()

	out := make([]Entry, 0, len(entries))
	seen := make(map[string]struct{}, len(entries))
	for i, e := range entries {
		if !ok[i] {
			continue
		}
		if _, dup := seen[e.Exec]; dup {
			continue
		}
		seen[e.Exec] = struct{}{}
		out = append(out, e)
	}
	return out
}

func parseDesktopFile(path string) (Entry, bool) {
	f, err := os.Open(path)
	if err != nil {
		return Entry{}, false
	}
	defer f.Close()

	var entry Entry
	entry.Path = path
	inSection := false
	noDisplay, hidden := false, false

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			inSection = line == "[Desktop Entry]"
			continue
		}
		if !inSection {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}
		key, val := parts[0], parts[1]
		switch key {
		case "Name":
			if entry.Name == "" {
				entry.Name = val
			}
		case "Exec":
			entry.Exec = val
		case "NoDisplay":
			noDisplay = val == "true"
		case "Hidden":
			hidden = val == "true"
		}
	}

	if entry.Name == "" || entry.Exec == "" || noDisplay || hidden {
		return Entry{}, false
	}
	entry.prepare()
	return entry, true
}

// pathBinDirs возвращает каталоги из $PATH в порядке поиска (плюс стандартные,
// если их там нет). Так в Tab попадают в том числе Flatpak-приложения из
// /var/lib/flatpak/exports/bin и пользовательский ~/.local/bin.
func pathBinDirs() []string {
	var dirs []string
	seen := make(map[string]struct{}, 16)
	add := func(dir string) {
		if dir == "" || !filepath.IsAbs(dir) {
			return
		}
		dir = filepath.Clean(dir)
		if _, ok := seen[dir]; ok {
			return
		}
		seen[dir] = struct{}{}
		dirs = append(dirs, dir)
	}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		add(dir)
	}
	add("/usr/local/bin")
	add("/usr/bin")
	return dirs
}

// scanPathBinaries собирает имена исполняемых файлов из каталогов $PATH.
//
// Было: os.Stat на каждый из ~3000 файлов (~5 мс) и обрезание расширения,
// из-за которого "python3.11" превращался в несуществующий "python3".
// Стало: ReadDir (тип файла берётся из dirent, без stat на каждый файл),
// настоящие имена и дедупликация после сортировки вместо map.
func scanPathBinaries() []string {
	dirs := pathBinDirs()
	out := make([]string, 0, 4096)
	for _, dir := range dirs {
		f, err := os.Open(dir)
		if err != nil {
			continue
		}
		des, _ := f.ReadDir(-1) // без сортировки: сортируем итоговый список
		f.Close()
		for _, de := range des {
			name := de.Name()
			if name == "" || name[0] == '.' || de.IsDir() {
				continue
			}
			out = append(out, name)
		}
	}
	sort.Strings(out)
	// /usr/local/bin и /usr/bin иногда дублируются (одинаковые имена).
	uniq := out[:0]
	for i, name := range out {
		if i > 0 && name == out[i-1] {
			continue
		}
		uniq = append(uniq, name)
	}
	return uniq
}

func splitHeadTail(s string) (string, string) {
	i := strings.IndexAny(s, " \t")
	if i < 0 {
		return s, ""
	}
	return s[:i], s[i:]
}

// ---------- флаги из mandb/man ----------

var flagTokenRe = regexp.MustCompile(`^--?[A-Za-z0-9][A-Za-z0-9_-]*`)

// manPath ищется в $PATH один раз: раньше exec.LookPath вызывался на каждый Tab.
var (
	manOnce sync.Once
	manPath string
)

// manAvailable сообщает, доступен ли man (и, следовательно, mandb-индекс).
func manAvailable() bool {
	manOnce.Do(func() { manPath, _ = exec.LookPath("man") })
	return manPath != ""
}

// flagsFromMan запускает `man <cmd>` и вытаскивает токены флагов
// из строк, начинающихся с "-". Используется MANWIDTH и MANPAGER=cat,
// чтобы получить плоский текст без интерактивного пейджера.
//
// Вызывается только из фоновой команды bubbletea, поэтому UI не подвисает.
// Таймаут защищает от зависшего man.
func flagsFromMan(cmd string) ([]string, bool) {
	if !manAvailable() {
		return nil, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	c := exec.CommandContext(ctx, manPath, cmd)
	c.Env = append(os.Environ(), "MANWIDTH=120", "MANPAGER=cat", "PAGER=cat")
	data, err := c.Output()
	if err != nil && len(data) == 0 {
		return nil, false
	}
	seen := map[string]bool{}
	var out []string
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "-") {
			continue
		}
		tok := flagTokenRe.FindString(line)
		if tok == "" {
			continue
		}
		if seen[tok] {
			continue
		}
		seen[tok] = true
		out = append(out, tok)
	}
	if len(out) == 0 {
		return nil, false
	}
	sort.Strings(out)
	return out, true
}

// ---------- поиск ближайшего .desktop ----------

func findClosestDesktop(query string, entries []Entry) (Entry, bool) {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return Entry{}, false
	}
	best := -1
	bestEntry := Entry{}
	for _, e := range entries {
		score := matchScore(q, e)
		if score > best {
			best = score
			bestEntry = e
		}
	}
	if best < 2 {
		return Entry{}, false
	}
	return bestEntry, true
}

func matchScore(q string, e Entry) int {
	name := e.lowerName()
	binName := e.lowerBin()

	score := 0
	if strings.Contains(name, q) {
		score += 4
	}
	if binName == q {
		score += 6
	} else if strings.Contains(binName, q) {
		score += 4
	}
	if strings.HasPrefix(name, q) || strings.HasPrefix(binName, q) {
		score += 3
	}

	d1 := levenshtein(q, name)
	d2 := levenshtein(q, binName)
	d := d1
	if d2 < d {
		d = d2
	}
	switch {
	case d == 0:
		score += 8
	case d == 1:
		score += 5
	case d == 2:
		score += 3
	case d == 3:
		score += 1
	}
	return score
}

// ---------- сортировка выдачи по качеству совпадения ----------

// Ярусы совпадения, от худшего к лучшему.
const (
	rankNone      = iota // совпадение только в полной строке Exec
	rankContains         // запрос встречается в середине названия/бинаря
	rankWordStart        // запрос начинается с начала слова
	rankPrefix           // запрос — начало названия/бинаря
	rankExact            // полное совпадение
)

const noPos = 1 << 30

// matchHit — найденная запись вместе с оценкой совпадения.
type matchHit struct {
	entry Entry
	rank  int
	pos   int
}

// rankMatch возвращает ярус совпадения и позицию первого вхождения запроса
// в название или имя бинаря (оба уже в нижнем регистре).
func rankMatch(q string, e *Entry) (rank, pos int) {
	pos = noPos
	check := func(s string) {
		i := strings.Index(s, q)
		if i < 0 {
			return
		}
		r := rankContains
		switch {
		case i == 0 && len(s) == len(q):
			r = rankExact
		case i == 0:
			r = rankPrefix
		case isWordStart(s, i):
			r = rankWordStart
		}
		if r > rank {
			rank, pos = r, i
		} else if r == rank && i < pos {
			pos = i
		}
	}
	check(e.lowerName())
	check(e.lowerBin())
	return rank, pos
}

// isWordStart сообщает, что с индекса i начинается слово: "file manager",
// "gnome-terminal", "org.gnome.Nautilus" и т.п.
func isWordStart(s string, i int) bool {
	if i <= 0 || i >= len(s) {
		return false
	}
	switch s[i-1] {
	case ' ', '\t', '-', '_', '.', '/', '(', '[', '{', ':', ',', '+', '&', '\'':
		return true
	}
	return false
}

func levenshtein(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	if len(ra) == 0 {
		return len(rb)
	}
	if len(rb) == 0 {
		return len(ra)
	}
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := 0; j <= len(rb); j++ {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			m := prev[j] + 1
			if cur[j-1]+1 < m {
				m = cur[j-1] + 1
			}
			if prev[j-1]+cost < m {
				m = prev[j-1] + cost
			}
			cur[j] = m
		}
		prev, cur = cur, prev
	}
	return prev[len(rb)]
}
