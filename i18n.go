package main

import "strings"

// messages holds every user-visible string of the interface. Formats use the
// fmt package verbs; the argument order is the same for all languages.
type messages struct {
	Title         string
	Search        string
	Hint          string
	NothingFound  string
	LoadingBins   string
	ManNotFound   string // %s: command
	NoFlags       string // %s: prefix, %s: command
	LoadingFlags  string // %s: command
	ManFailed     string // %s: command, %s: command
	NotFoundClose string // %s: name, %s: command
	NotFound      string // %s: typed line
	Error         string // %s: error text
	ConfigError   string // %s: error text
}

// translations maps a language code to its interface strings.
var translations = map[string]messages{
	"en": {
		Title:         "Application launcher",
		Search:        "Search: ",
		Hint:          "↑/↓ select · PgUp/PgDn · Home/End · Tab: binary/flag (man) · Enter run · Esc quit",
		NothingFound:  "  nothing found",
		LoadingBins:   "the binary list is still loading…",
		ManNotFound:   "man/mandb not found. Try: %s --help",
		NoFlags:       "no flags with prefix “%s” in the man page for %s",
		LoadingFlags:  "loading flags from man for %s…",
		ManFailed:     "failed to read the man page for %s. Try: %s --help",
		NotFoundClose: "not found in $PATH; substituted the closest match: %s (%s). Press Enter to run.",
		NotFound:      "not found in $PATH: %s",
		Error:         "error: %s",
		ConfigError:   "config error: %s",
	},
	"ru": {
		Title:         "Лаунчер приложений",
		Search:        "Поиск: ",
		Hint:          "↑/↓ выбор · PgUp/PgDn · Home/End · Tab: бинарь/флаг (man) · Enter запуск · Esc выход",
		NothingFound:  "  ничего не найдено",
		LoadingBins:   "список бинарей ещё загружается…",
		ManNotFound:   "man/mandb не найден. Попробуйте: %s --help",
		NoFlags:       "нет флагов с префиксом «%s» в man для %s",
		LoadingFlags:  "загружаю флаги из man для %s…",
		ManFailed:     "не удалось получить man-страницу для %s. Попробуйте: %s --help",
		NotFoundClose: "не найдено в $PATH; подставлено ближайшее: %s (%s). Enter — запустить.",
		NotFound:      "не найдено в $PATH: %s",
		Error:         "ошибка: %s",
		ConfigError:   "ошибка конфигурации: %s",
	},
	"fr": {
		Title:         "Lanceur d'applications",
		Search:        "Recherche : ",
		Hint:          "↑/↓ sélection · PgUp/PgDn · Home/End · Tab : binaire/drapeau (man) · Entrée lancer · Échap quitter",
		NothingFound:  "  aucun résultat",
		LoadingBins:   "la liste des binaires se charge…",
		ManNotFound:   "man/mandb introuvable. Essayez : %s --help",
		NoFlags:       "aucun drapeau avec le préfixe « %s » dans la page man de %s",
		LoadingFlags:  "chargement des drapeaux depuis man pour %s…",
		ManFailed:     "impossible de lire la page man de %s. Essayez : %s --help",
		NotFoundClose: "introuvable dans $PATH ; correspondance la plus proche : %s (%s). Appuyez sur Entrée pour lancer.",
		NotFound:      "introuvable dans $PATH : %s",
		Error:         "erreur : %s",
		ConfigError:   "erreur de configuration : %s",
	},
}

// messagesFor returns the messages for a language code, falling back to English
// for empty or unknown codes.
func messagesFor(code string) messages {
	code = strings.ToLower(strings.TrimSpace(code))
	if msg, ok := translations[code]; ok {
		return msg
	}
	return translations["en"]
}
