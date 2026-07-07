package config

import (
	"flag"
	"os"
	"sync"
)

// Config holds app-wide configuration.
type Config struct {
	Region      string
	ShowVersion bool
}

var (
	cfg      Config
	loadOnce sync.Once
)

// Load parses flags/env and returns the singleton configuration.
func Load() Config {
	loadOnce.Do(func() {
		cfg = parse(flag.CommandLine, os.Args[1:])
	})
	return cfg
}

// parse registers the supported flags on fs and parses args, so tests can inject their own FlagSet.
func parse(fs *flag.FlagSet, args []string) Config {
	region := fs.String("region", os.Getenv("AWS_REGION"), "AWS region (overrides AWS_REGION)")
	showVersion := fs.Bool("version", false, "print version and exit")
	if !fs.Parsed() {
		_ = fs.Parse(args)
	}

	return Config{
		Region:      *region,
		ShowVersion: *showVersion,
	}
}
