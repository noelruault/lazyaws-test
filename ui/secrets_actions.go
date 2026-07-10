// secrets_actions.go — the Secrets panel's `m` actions menu (contract §2.15
// HIGH parity): manual rotation, delete with recovery window, restore/cancel
// pending deletion. None of these touch the secret value. `v` (reveal/mask)
// also lives here since it's a per-item action bound on the "secrets" view.
package ui

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/fatih/color"
	"github.com/jesseduffield/gocui"

	"github.com/noelruault/lazyaws/apps/aws"
	"github.com/noelruault/lazyaws/ui/types"
)

func (gui *Gui) handleSecretsActionsMenu(g *gocui.Gui, v *gocui.View) error {
	secret, err := gui.Panels.Secrets.GetSelectedItem()
	if err != nil {
		return nil
	}

	var items []*types.MenuItem
	if secret.DeletedDate != nil {
		items = append(items, &types.MenuItem{
			Label:   "Restore (cancel pending deletion)",
			OnPress: func() error { return gui.handleSecretsRestore(secret) },
		})
	} else {
		items = append(items,
			&types.MenuItem{Label: "Rotate secret immediately", OnPress: func() error { return gui.handleSecretsRotate(secret) }},
			&types.MenuItem{Label: "Delete secret", OnPress: func() error { return gui.handleSecretsDelete(secret) }},
		)
	}

	return gui.Menu(CreateMenuOptions{Title: "Secrets actions", Items: items})
}

func (gui *Gui) handleSecretsRotate(secret *aws.SecretSummary) error {
	return gui.createConfirmationPanel("Rotate secret", fmt.Sprintf("Rotate %s immediately?", secret.Name), func(g *gocui.Gui, v *gocui.View) error {
		return gui.WithWaitingStatus("rotating secret", func() error {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			return gui.Client.RotateSecret(ctx, secret.Name)
		})
	}, nil)
}

// handleSecretsDelete prompts for a recovery window (7-30 days, blank = AWS's
// own 30-day default) then confirms — red, names the secret, and states that
// restore is available via `m` before the window elapses. Delete ships paired
// with restore so it's never a one-way door in the TUI (contract §2.15).
func (gui *Gui) handleSecretsDelete(secret *aws.SecretSummary) error {
	return gui.createPromptPanel(fmt.Sprintf("Recovery window in days (7-30, blank = 30) for %s", secret.Name), func(g *gocui.Gui, v *gocui.View) error {
		days, err := parseSecretsRecoveryWindow(gui.trimmedContent(v))
		if err != nil {
			return gui.createErrorPanel(err.Error())
		}
		return gui.createConfirmationPanel("Delete secret", secretsDeletePrompt(secret.Name, days), func(g *gocui.Gui, v *gocui.View) error {
			return gui.WithWaitingStatus("deleting secret", func() error {
				ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				defer cancel()
				return gui.Client.DeleteSecret(ctx, secret.Name, days)
			})
		}, nil)
	})
}

// parseSecretsRecoveryWindow returns 0 (meaning "let AWS default to 30 days")
// for blank input, otherwise validates the AWS-enforced 7-30 day range.
func parseSecretsRecoveryWindow(input string) (int64, error) {
	if input == "" {
		return 0, nil
	}
	days, err := strconv.ParseInt(input, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid number of days: %q", input)
	}
	if days < 7 || days > 30 {
		return 0, fmt.Errorf("recovery window must be 7-30 days, got %d", days)
	}
	return days, nil
}

func secretsDeletePrompt(name string, days int64) string {
	window := "30 days (AWS default)"
	if days > 0 {
		window = fmt.Sprintf("%d days", days)
	}
	prompt := fmt.Sprintf("Delete %s after a %s recovery window? Restore via the actions menu before then, or it's gone for good.", name, window)
	return color.New(color.FgRed).SprintFunc()(prompt)
}

func (gui *Gui) handleSecretsRestore(secret *aws.SecretSummary) error {
	return gui.createConfirmationPanel("Restore secret", fmt.Sprintf("Cancel pending deletion for %s?", secret.Name), func(g *gocui.Gui, v *gocui.View) error {
		return gui.WithWaitingStatus("restoring secret", func() error {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			return gui.Client.RestoreSecret(ctx, secret.Name)
		})
	}, nil)
}

// handleSecretsToggleReveal flips the reveal flag for the selected secret and
// re-renders through the normal HandleSelect path — the context cache key
// already encodes the reveal flag (secrets_panel.go), so this naturally
// triggers a fresh (or masked) render via the TaskManager, no direct view
// mutation needed here.
func (gui *Gui) handleSecretsToggleReveal(g *gocui.Gui, v *gocui.View) error {
	secret, err := gui.Panels.Secrets.GetSelectedItem()
	if err != nil {
		return nil
	}
	gui.secretsReveal = secretsToggleReveal(gui.secretsReveal, secret.Name)
	return gui.Panels.Secrets.HandleSelect()
}
