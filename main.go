package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "ошибка: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	var (
		layoutIndex = flag.Int("layout", 1,
			"раскладка, включаемая при открытии (1 — первая в xkb_rules_layout, 0 — не переключать)")
		layoutBack = flag.Bool("restore-layout", false,
			"вернуть прежнюю раскладку при выходе из лаунчера")
		timing = flag.Bool("timing", false,
			"напечатать тайминги запуска в stderr (после выхода)")
	)
	flag.Parse()

	start := time.Now()

	// Раскладка переключается до первого кадра: ввод сразу идёт латиницей.
	if restore := setupLayout(*layoutIndex > 0, *layoutIndex-1, *layoutBack); restore != nil {
		defer restore()
	}

	// Сканирование .desktop и $PATH (после оптимизаций ~0.5 мс вместо ~7 мс).
	m := initialModel()
	scanned := time.Now()

	p := tea.NewProgram(m, tea.WithAltScreen())
	_, err := p.Run()

	if *timing {
		fmt.Fprintf(os.Stderr,
			"\n[timing] раскладка+скан: %v · готово к показу: %v · всего: %v\n",
			scanned.Sub(start), scanned.Sub(start), time.Since(start))
	}
	return err
}
