// impromptu is a TUI prompt optimizer for the current directory.
//
// Usage:
//	impromptu [flags]
//
// Flags:
//	-dir string   Directory to scan (default: current working directory)
//	-model string Ollama model tag (overrides IMPROMPTU_MODEL)
//	-host string  Ollama server URL (overrides OLLAMA_HOST)
//	-version      Print version and exit
//
// Environment variables:
//
//	OLLAMA_HOST      Ollama server URL (default: http://localhost:11434)
//	IMPROMPTU_MODEL  Model tag to use (default: kimi-k2.6:cloud)
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	tea "charm.land/bubbletea/v2"

	"github.com/andrei/impromptu/internal/ollama"
	"github.com/andrei/impromptu/internal/tui"
)

const version = "0.1.0"

type config struct {
	dir         string
	host        string
	model       string
	showVersion bool
}

func parseConfig() (config, error) {
	var cfg config
	flag.StringVar(&cfg.dir, "dir", "", "Directory to scan (default: current working directory)")
	flag.StringVar(&cfg.host, "host", "", "Ollama server URL (overrides OLLAMA_HOST)")
	flag.StringVar(&cfg.model, "model", "", "Ollama model tag (overrides IMPROMPTU_MODEL)")
	flag.BoolVar(&cfg.showVersion, "version", false, "Print version and exit")
	flag.Parse()

	if cfg.dir == "" {
		wd, err := os.Getwd()
		if err != nil {
			return config{}, fmt.Errorf("get working directory: %w", err)
		}
		cfg.dir = wd
	}

	if cfg.host == "" {
		cfg.host = os.Getenv("OLLAMA_HOST")
	}
	if cfg.model == "" {
		cfg.model = os.Getenv("IMPROMPTU_MODEL")
	}

	return cfg, nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "impromptu:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := parseConfig()
	if err != nil {
		return err
	}

	if cfg.showVersion {
		fmt.Println("impromptu", version)
		return nil
	}

	client := ollama.New(cfg.host, cfg.model)
	if client.Model == "" {
		client.Model = ollama.DefaultModel
	}
	if client.Host == "" {
		client.Host = ollama.DefaultHost
	}

	// Wire the TUI model. It starts the background scanner itself in Init.
	modelUI := tui.New(client, cfg.dir)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	p := tea.NewProgram(modelUI, tea.WithContext(ctx), tea.WithOutput(os.Stdout))

	_, err = p.Run()
	if ctx.Err() != nil {
		// Interrupted by signal; treat as clean exit.
		return nil
	}
	return err
}
