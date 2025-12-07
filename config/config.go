package config

import (
	"flag"
	"os"
	"sync"
)

// Config holds app-wide configuration.
type Config struct {
	Region string
}

var (
	cfg      Config
	loadOnce sync.Once
)

// Load parses flags/env and returns the singleton configuration.
func Load() Config {
	loadOnce.Do(func() {
		defaultRegion := os.Getenv("AWS_REGION")
		region := flag.String("region", defaultRegion, "AWS region (overrides AWS_REGION)")
		if !flag.Parsed() {
			_ = flag.CommandLine.Parse(os.Args[1:])
		}

		cfg = Config{
			Region: *region,
		}
	})
	return cfg
}
