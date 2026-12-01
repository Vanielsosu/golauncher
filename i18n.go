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

// translations maps a language code to its interface strings. The set covers
// the ten most used languages of the major software ecosystems.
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
	"es": {
		Title:         "Lanzador de aplicaciones",
		Search:        "Buscar: ",
		Hint:          "↑/↓ seleccionar · PgUp/PgDn · Home/End · Tab: binario/opción (man) · Enter ejecutar · Esc salir",
		NothingFound:  "  sin resultados",
		LoadingBins:   "la lista de binarios aún se está cargando…",
		ManNotFound:   "man/mandb no encontrado. Prueba: %s --help",
		NoFlags:       "no hay opciones con el prefijo «%s» en la página man de %s",
		LoadingFlags:  "cargando opciones desde man para %s…",
		ManFailed:     "no se pudo leer la página man de %s. Prueba: %s --help",
		NotFoundClose: "no encontrado en $PATH; se usó la coincidencia más cercana: %s (%s). Pulsa Enter para ejecutar.",
		NotFound:      "no encontrado en $PATH: %s",
		Error:         "error: %s",
		ConfigError:   "error de configuración: %s",
	},
	"de": {
		Title:         "Anwendungsstarter",
		Search:        "Suche: ",
		Hint:          "↑/↓ auswählen · PgUp/PgDn · Home/End · Tab: Programm/Flag (man) · Enter starten · Esc beenden",
		NothingFound:  "  keine Treffer",
		LoadingBins:   "die Liste der Programme wird noch geladen…",
		ManNotFound:   "man/mandb nicht gefunden. Versuche: %s --help",
		NoFlags:       "keine Flags mit Präfix „%s“ in der man-Seite von %s",
		LoadingFlags:  "Flags aus man für %s werden geladen…",
		ManFailed:     "man-Seite für %s konnte nicht gelesen werden. Versuche: %s --help",
		NotFoundClose: "nicht in $PATH gefunden; nächste Übereinstimmung eingesetzt: %s (%s). Enter zum Starten.",
		NotFound:      "nicht in $PATH gefunden: %s",
		Error:         "Fehler: %s",
		ConfigError:   "Konfigurationsfehler: %s",
	},
	"it": {
		Title:         "Avvio applicazioni",
		Search:        "Cerca: ",
		Hint:          "↑/↓ seleziona · PgUp/PgDn · Home/End · Tab: binario/opzione (man) · Invio avvia · Esc esci",
		NothingFound:  "  nessun risultato",
		LoadingBins:   "l'elenco dei binari è ancora in caricamento…",
		ManNotFound:   "man/mandb non trovato. Prova: %s --help",
		NoFlags:       "nessuna opzione con il prefisso «%s» nella pagina man di %s",
		LoadingFlags:  "caricamento delle opzioni da man per %s…",
		ManFailed:     "impossibile leggere la pagina man di %s. Prova: %s --help",
		NotFoundClose: "non trovato in $PATH; inserita la corrispondenza più vicina: %s (%s). Premi Invio per avviare.",
		NotFound:      "non trovato in $PATH: %s",
		Error:         "errore: %s",
		ConfigError:   "errore di configurazione: %s",
	},
	"pt": {
		Title:         "Iniciador de aplicativos",
		Search:        "Buscar: ",
		Hint:          "↑/↓ selecionar · PgUp/PgDn · Home/End · Tab: binário/opção (man) · Enter executar · Esc sair",
		NothingFound:  "  nada encontrado",
		LoadingBins:   "a lista de binários ainda está carregando…",
		ManNotFound:   "man/mandb não encontrado. Tente: %s --help",
		NoFlags:       "nenhuma opção com o prefixo «%s» na página man de %s",
		LoadingFlags:  "carregando opções do man para %s…",
		ManFailed:     "não foi possível ler a página man de %s. Tente: %s --help",
		NotFoundClose: "não encontrado no $PATH; usada a correspondência mais próxima: %s (%s). Pressione Enter para executar.",
		NotFound:      "não encontrado no $PATH: %s",
		Error:         "erro: %s",
		ConfigError:   "erro de configuração: %s",
	},
	"zh": {
		Title:         "应用启动器",
		Search:        "搜索：",
		Hint:          "↑/↓ 选择 · PgUp/PgDn · Home/End · Tab：命令/参数（man）· Enter 运行 · Esc 退出",
		NothingFound:  "  没有匹配项",
		LoadingBins:   "命令列表仍在加载…",
		ManNotFound:   "未找到 man/mandb。试试：%s --help",
		NoFlags:       "在 %s 的 man 页面中没有以“%s”开头的参数",
		LoadingFlags:  "正在从 man 加载 %s 的参数…",
		ManFailed:     "无法读取 %s 的 man 页面。试试：%s --help",
		NotFoundClose: "$PATH 中未找到；已替换为最接近的匹配：%s（%s）。按 Enter 运行。",
		NotFound:      "$PATH 中未找到：%s",
		Error:         "错误：%s",
		ConfigError:   "配置错误：%s",
	},
	"ja": {
		Title:         "アプリケーションランチャー",
		Search:        "検索: ",
		Hint:          "↑/↓ 選択 · PgUp/PgDn · Home/End · Tab: コマンド/フラグ (man) · Enter 実行 · Esc 終了",
		NothingFound:  "  該当なし",
		LoadingBins:   "コマンド一覧を読み込み中…",
		ManNotFound:   "man/mandb が見つかりません。次を試してください: %s --help",
		NoFlags:       "%s の man ページに「%s」で始まるフラグはありません",
		LoadingFlags:  "%s の man からフラグを読み込み中…",
		ManFailed:     "%s の man ページを読み込めませんでした。次を試してください: %s --help",
		NotFoundClose: "$PATH に見つかりません。最も近い候補を入力しました: %s (%s)。Enter で実行します。",
		NotFound:      "$PATH に見つかりません: %s",
		Error:         "エラー: %s",
		ConfigError:   "設定エラー: %s",
	},
	"ko": {
		Title:         "애플리케이션 런처",
		Search:        "검색: ",
		Hint:          "↑/↓ 선택 · PgUp/PgDn · Home/End · Tab: 실행 파일/플래그 (man) · Enter 실행 · Esc 종료",
		NothingFound:  "  결과 없음",
		LoadingBins:   "실행 파일 목록을 불러오는 중…",
		ManNotFound:   "man/mandb를 찾을 수 없습니다. 다음을 시도하세요: %s --help",
		NoFlags:       "%s의 man 페이지에 '%s'(으)로 시작하는 플래그가 없습니다",
		LoadingFlags:  "%s의 man에서 플래그를 불러오는 중…",
		ManFailed:     "%s의 man 페이지를 읽을 수 없습니다. 다음을 시도하세요: %s --help",
		NotFoundClose: "$PATH에서 찾을 수 없습니다. 가장 가까운 항목으로 대체했습니다: %s (%s). Enter로 실행하세요.",
		NotFound:      "$PATH에서 찾을 수 없습니다: %s",
		Error:         "오류: %s",
		ConfigError:   "설정 오류: %s",
	},
}

// messagesFor returns the messages for a language code, falling back to English
// for empty or unknown codes. Locale variants such as "pt-BR" or "zh_CN" are
// matched by their base language ("pt", "zh").
func messagesFor(code string) messages {
	code = strings.ToLower(strings.TrimSpace(code))
	if msg, ok := translations[code]; ok {
		return msg
	}
	if i := strings.IndexAny(code, "-_."); i > 0 {
		if msg, ok := translations[code[:i]]; ok {
			return msg
		}
	}
	return translations["en"]
}
