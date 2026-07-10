// secrets_actions.go — the Secrets panel's `m` actions menu (contract §2.15
// HIGH parity): manual rotation, delete with recovery window, restore/cancel
// pending deletion. None of these touch the secret value. `v` (reveal/mask)
// also lives here since it's a per-item action bound on the "secrets" view.
package ui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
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
			&types.MenuItem{Label: "Edit rotation schedule", OnPress: func() error { return gui.handleSecretsEditRotation(secret) }},
			&types.MenuItem{Label: "Delete secret", OnPress: func() error { return gui.handleSecretsDelete(secret) }},
			&types.MenuItem{Label: "Add replica region(s)", OnPress: func() error { return gui.handleSecretsAddReplicaRegions(secret) }},
		)
		if secret.HasReplication {
			items = append(items, &types.MenuItem{Label: "Remove replica region(s)", OnPress: func() error { return gui.handleSecretsRemoveReplicaRegions(secret) }})
		}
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

// handleSecretsAddReplicaRegions prompts for one or more comma-separated
// region codes then confirms before calling ReplicateSecretToRegions. The
// result shows up in the existing Replication block on the Config tab, no
// separate confirmation view needed.
func (gui *Gui) handleSecretsAddReplicaRegions(secret *aws.SecretSummary) error {
	return gui.createPromptPanel(fmt.Sprintf("Region(s) to add for %s (comma-separated)", secret.Name), func(g *gocui.Gui, v *gocui.View) error {
		regions, err := parseSecretsRegionList(gui.trimmedContent(v))
		if err != nil {
			return gui.createErrorPanel(err.Error())
		}
		return gui.createConfirmationPanel("Add replica region(s)", fmt.Sprintf("Replicate %s to %s?", secret.Name, strings.Join(regions, ", ")), func(g *gocui.Gui, v *gocui.View) error {
			return gui.WithWaitingStatus("adding replica region(s)", func() error {
				ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				defer cancel()
				return gui.Client.ReplicateSecretToRegions(ctx, secret.Name, regions)
			})
		}, nil)
	})
}

// handleSecretsRemoveReplicaRegions mirrors the add flow but removes replica
// regions instead.
func (gui *Gui) handleSecretsRemoveReplicaRegions(secret *aws.SecretSummary) error {
	return gui.createPromptPanel(fmt.Sprintf("Region(s) to remove for %s (comma-separated)", secret.Name), func(g *gocui.Gui, v *gocui.View) error {
		regions, err := parseSecretsRegionList(gui.trimmedContent(v))
		if err != nil {
			return gui.createErrorPanel(err.Error())
		}
		return gui.createConfirmationPanel("Remove replica region(s)", fmt.Sprintf("Remove replication of %s from %s?", secret.Name, strings.Join(regions, ", ")), func(g *gocui.Gui, v *gocui.View) error {
			return gui.WithWaitingStatus("removing replica region(s)", func() error {
				ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				defer cancel()
				return gui.Client.RemoveSecretReplicaRegions(ctx, secret.Name, regions)
			})
		}, nil)
	})
}

// handleSecretsEditRotation prompts for a rotation Lambda ARN then an
// interval in days, confirms, then calls ConfigureSecretRotation
// (RotateImmediately: false — schedules future rotations, doesn't trigger
// one now; that's handleSecretsRotate's job).
func (gui *Gui) handleSecretsEditRotation(secret *aws.SecretSummary) error {
	return gui.createPromptPanel(fmt.Sprintf("Rotation Lambda ARN for %s", secret.Name), func(g *gocui.Gui, v *gocui.View) error {
		lambdaARN := gui.trimmedContent(v)
		if lambdaARN == "" {
			return gui.createErrorPanel("Lambda ARN is required")
		}
		return gui.createPromptPanel(fmt.Sprintf("Rotate every N days (1-1000) for %s", secret.Name), func(g *gocui.Gui, v *gocui.View) error {
			days, err := parseSecretsRotationDays(gui.trimmedContent(v))
			if err != nil {
				return gui.createErrorPanel(err.Error())
			}
			prompt := fmt.Sprintf("Set %s to rotate automatically every %d days using %s?", secret.Name, days, lambdaARN)
			return gui.createConfirmationPanel("Edit rotation schedule", prompt, func(g *gocui.Gui, v *gocui.View) error {
				return gui.WithWaitingStatus("configuring rotation schedule", func() error {
					ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
					defer cancel()
					return gui.Client.ConfigureSecretRotation(ctx, secret.Name, lambdaARN, days)
				})
			}, nil)
		})
	})
}

// parseSecretsRotationDays validates the AWS-enforced 1-1000 day range for
// RotationRules.AutomaticallyAfterDays.
func parseSecretsRotationDays(input string) (int32, error) {
	days, err := strconv.ParseInt(input, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("invalid number of days: %q", input)
	}
	if days < 1 || days > 1000 {
		return 0, fmt.Errorf("rotation interval must be 1-1000 days, got %d", days)
	}
	return int32(days), nil
}

// parseSecretsRegionList splits a comma-separated region list, trimming
// whitespace and rejecting an empty result.
func parseSecretsRegionList(input string) ([]string, error) {
	var regions []string
	for _, part := range strings.Split(input, ",") {
		r := strings.TrimSpace(part)
		if r != "" {
			regions = append(regions, r)
		}
	}
	if len(regions) == 0 {
		return nil, fmt.Errorf("at least one region code is required")
	}
	return regions, nil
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
