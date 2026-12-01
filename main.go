package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// version is set at build time:
//
//	go build -ldflags "-X main.version=0.1.0"
var version = "dev"

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	var (
		layoutIndex = flag.Int("layout", 1,
			"layout to select on start (1 = first layout in xkb_rules_layout, 0 = do not switch)")
		layoutBack = flag.Bool("restore-layout", false,
			"restore the previous layout when the launcher exits")
		timing = flag.Bool("timing", false,
			"print startup timings to stderr after exit")
		showVersion = flag.Bool("version", false, "print the version and exit")
		configFile  = flag.String("config", "",
			"path to the config file (default: $XDG_CONFIG_HOME/golauncher/config.toml)")
	)
	flag.Parse()

	if *showVersion {
		fmt.Printf("golauncher %s\n", version)
		return nil
	}

	start := time.Now()

	// The layout is switched before the first frame: input is Latin right away.
	if restore := setupLayout(*layoutIndex > 0, *layoutIndex-1, *layoutBack); restore != nil {
		defer restore()
	}

	// Configuration: created with defaults on the first run.
	cfg, cfgErr := loadConfig(*configFile)

	// Scanning .desktop and $PATH (after optimisation ~0.5 ms instead of ~7 ms).
	m := newModel(cfg, cfgErr)
	scanned := time.Now()

	p := tea.NewProgram(m, tea.WithAltScreen())
	_, err := p.Run()

	if *timing {
		fmt.Fprintf(os.Stderr,
			"\n[timing] layout+scan: %v · ready to show: %v · total: %v\n",
			scanned.Sub(start), scanned.Sub(start), time.Since(start))
	}
	return err
}
