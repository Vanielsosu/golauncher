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

	// Precomputed search keys: filled during scanning so that strings.ToLower is
	// not called for every entry on every keystroke.
	nameLower string
	execLower string
	binLower  string
}

// prepare fills the search keys of an entry.
func (e *Entry) prepare() {
	e.nameLower = strings.ToLower(e.Name)
	e.execLower = strings.ToLower(e.Exec)
	e.binLower = strings.ToLower(binNameOf(e.Exec))
}

// binNameOf returns the executable name from an Exec line. For Flatpak it is
// the application ID: "flatpak run org.gnome.baobab" → "org.gnome.baobab", so
// that search, Tab and Enter work with the application name, not "flatpak".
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
	// For AppImage the "binary" is the file name without the suffix, so that Tab
	// and Enter work with the application name: myapp.appimage → myapp.
	if strings.HasSuffix(strings.ToLower(base), ".appimage") {
		base = base[:len(base)-len(".appimage")]
	}
	return base
}

// Getters for entries not built by parseDesktopFile (tests, manual
// construction): keys are computed lazily, once.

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

// desktopDirs returns the .desktop directories in priority order: user ones,
// then XDG_DATA_DIRS, then the Flatpak export.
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

	// Flatpak: system-wide and per-user application export.
	add("/var/lib/flatpak/exports/share/applications")
	if home != "" {
		add(filepath.Join(home, ".local", "share", "flatpak", "exports", "share", "applications"))
	}

	// Snap and Nix (when installed).
	add("/var/lib/snapd/desktop/applications")
	if home != "" {
		add(filepath.Join(home, ".nix-profile", "share", "applications"))
	}
	add("/nix/var/nix/profiles/default/share/applications")

	// Classic paths, for unusual environments.
	if home != "" {
		add(filepath.Join(home, ".local", "share", "applications"))
	}
	add("/usr/local/share/applications")
	add("/usr/share/applications")
	return dirs
}

func scanDesktopFiles() []Entry {
	dirs := desktopDirs()

	// One getdents per directory instead of filepath.Glob, which also adds
	// pattern matching for every name.
	var paths []string
	for _, dir := range dirs {
		f, err := os.Open(dir)
		if err != nil {
			continue
		}
		des, _ := f.ReadDir(-1) // unsorted: the order does not matter here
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

	// .desktop files are parsed in parallel: every file is an independent open and
	// read. The result order is preserved.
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

// pathBinDirs returns the $PATH directories in search order (plus the standard
// ones if they are missing and the extra directories from the configuration).
// This is how Flatpak applications from /var/lib/flatpak/exports/bin, the
// user's ~/.local/bin and custom directories reach Tab.
func pathBinDirs(extra []string) []string {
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
	for _, dir := range extra {
		add(expandHome(strings.TrimSpace(dir)))
	}
	add("/usr/local/bin")
	add("/usr/bin")
	return dirs
}

// scanPathBinaries collects executable names from the $PATH directories.
//
// Before: os.Stat for each of ~3000 files (~5 ms) and extension trimming that
// turned "python3.11" into a non-existent "python3".
// Now: ReadDir (the file type comes from the dirent, no stat per file), real
// names and deduplication after sorting instead of a map.
func scanPathBinaries(extra []string) []string {
	dirs := pathBinDirs(extra)
	out := make([]string, 0, 4096)
	for _, dir := range dirs {
		f, err := os.Open(dir)
		if err != nil {
			continue
		}
		des, _ := f.ReadDir(-1) // unsorted: the final list is sorted below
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
	// /usr/local/bin and /usr/bin sometimes contain the same names.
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

// ---------- flags from mandb/man ----------

var flagTokenRe = regexp.MustCompile(`^--?[A-Za-z0-9][A-Za-z0-9_-]*`)

// manPath is looked up in $PATH once: exec.LookPath used to run on every Tab.
var (
	manOnce sync.Once
	manPath string
)

// manAvailable reports whether man (and therefore the mandb index) is available.
func manAvailable() bool {
	manOnce.Do(func() { manPath, _ = exec.LookPath("man") })
	return manPath != ""
}

// flagsFromMan runs `man <cmd>` and extracts flag tokens from lines that start
// with "-". MANWIDTH and MANPAGER=cat are used to get plain text without an
// interactive pager.
//
// It is only called from a bubbletea background command, so the UI never freezes.
// The timeout protects against a hung man.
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

// ---------- closest .desktop lookup ----------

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

// ---------- ranking of the results by match quality ----------

// Match tiers, from worst to best.
const (
	rankNone      = iota // match only in the full Exec line
	rankContains         // query appears in the middle of the name/binary
	rankWordStart        // query starts at a word boundary
	rankPrefix           // query is a prefix of the name/binary
	rankExact            // exact match
)

const noPos = 1 << 30

// matchHit is a matched entry together with its match score.
type matchHit struct {
	entry Entry
	rank  int
	pos   int
}

// rankMatch returns the match tier and the position of the first occurrence of
// the query in the name or the binary name (both already lowercase).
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

// isWordStart reports whether a word starts at index i: "file manager",
// "gnome-terminal", "org.gnome.Nautilus" and so on.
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
