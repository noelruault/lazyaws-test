package main

import (
	"fmt"
	"os"

	"github.com/noelruault/lazyawschic/config"
	"github.com/noelruault/lazyawschic/ui"
)

func main() {
	if err := ui.Run(config.Load()); err != nil {
		fmt.Println("error:", err)
		os.Exit(1)
	}
}
