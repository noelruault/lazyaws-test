package main

import (
	"fmt"
	"os"

	"github.com/noelruault/lazyaws/config"
	"github.com/noelruault/lazyaws/ui"
)

// version is set at build time via -ldflags "-X main.version=...".
var version = "dev"

func main() {
	cfg := config.Load()
	if cfg.ShowVersion {
		fmt.Println("lazyaws " + version)
		return
	}
	if err := ui.Run(cfg); err != nil {
		fmt.Println("error:", err)
		os.Exit(1)
	}
}
