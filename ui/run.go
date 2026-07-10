// run.go — bootstrap wiring (contract §2.19). Builds the AWS client for the
// environment's default profile, then starts the gocui event loop.
package ui

import (
	"context"
	"os"

	awsapp "github.com/noelruault/lazyaws/apps/aws"
	"github.com/noelruault/lazyaws/config"
)

// Run boots the TUI. Client creation failure is non-fatal: the UI starts in a
// "no credentials" state with the profile panel focused so the user can pick
// a working profile instead of crashing.
func Run(cfg config.Config) error {
	client, _ := awsapp.NewClient(context.Background(), &awsapp.Config{Region: cfg.Region})

	gui, err := NewGui(&cfg, client, make(chan error))
	if err != nil {
		return err
	}
	gui.CurrentProfile = os.Getenv("AWS_PROFILE")

	return gui.Run()
}
