package config

import (
	"flag"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
)

// Config holds app-wide configuration.
type Config struct {
	Region      string
	ShowVersion bool
	Debug       bool
	User        UserConfig
}

var (
	cfg      Config
	loadOnce sync.Once
)

// Load parses flags/env, loads the user config file (missing file = defaults), wires up -debug logging, and returns the singleton configuration.
func Load() Config {
	loadOnce.Do(func() {
		cfg = parse(flag.CommandLine, os.Args[1:])

		if user, err := LoadUserConfig(); err == nil {
			cfg.User = user
		} else {
			cfg.User = DefaultUserConfig()
		}

		setupLogging(cfg.Debug)
	})
	return cfg
}

// parse registers the supported flags on fs and parses args, so tests can inject their own FlagSet.
func parse(fs *flag.FlagSet, args []string) Config {
	region := fs.String("region", os.Getenv("AWS_REGION"), "AWS region (overrides AWS_REGION)")
	showVersion := fs.Bool("version", false, "print version and exit")
	debug := fs.Bool("debug", false, "log to ~/.lazyaws/debug.log instead of discarding")
	if !fs.Parsed() {
		_ = fs.Parse(args)
	}

	return Config{
		Region:      *region,
		ShowVersion: *showVersion,
		Debug:       *debug,
	}
}

// setupLogging routes the default slog logger to ~/.lazyaws/debug.log when debug is set, else discards it — gocui owns the terminal, so an unrouted default logger writing to stderr would corrupt the screen.
func setupLogging(debug bool) {
	if !debug {
		slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
		return
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	dir := filepath.Join(home, ".lazyaws")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(dir, "debug.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(f, nil)))
}
