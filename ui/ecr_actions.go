// ecr_actions.go — the ECR panel's `m` actions menu (contract §2.14 HIGH
// parity): lifecycle policy create/edit + dry-run preview, delete image,
// delete repository (confirmation-gated, force-delete if non-empty).
package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/fatih/color"
	"github.com/jesseduffield/gocui"

	"github.com/noelruault/lazyaws/apps/aws"
	"github.com/noelruault/lazyaws/ui/types"
)

func (gui *Gui) handleECRActionsMenu(g *gocui.Gui, v *gocui.View) error {
	repo, err := gui.Panels.ECR.GetSelectedItem()
	if err != nil {
		return nil
	}

	tagMutabilityLabel := "Enable tag immutability"
	if repo.TagMutability == "IMMUTABLE" {
		tagMutabilityLabel = "Disable tag immutability"
	}

	scanOnPushLabel := "Enable scan-on-push"
	if repo.ScanOnPush {
		scanOnPushLabel = "Disable scan-on-push"
	}

	items := []*types.MenuItem{
		{Label: tagMutabilityLabel, OnPress: func() error { return gui.handleECRToggleTagMutability(repo) }},
		{Label: scanOnPushLabel, OnPress: func() error { return gui.handleECRToggleScanOnPush(repo) }},
		{Label: "Edit lifecycle policy", OnPress: func() error { return gui.handleECREditLifecyclePolicy(repo) }},
		{Label: "Preview lifecycle policy (dry run)", OnPress: func() error { return gui.handleECRPreviewLifecyclePolicy(repo) }},
		{Label: "Delete image", OnPress: func() error { return gui.handleECRDeleteImage(repo) }},
		{Label: "Delete repository", OnPress: func() error { return gui.handleECRDeleteRepository(repo) }},
	}

	return gui.Menu(CreateMenuOptions{Title: "ECR actions", Items: items})
}

// handleECREditLifecyclePolicy prompts for JSON policy text then confirms
// before PutLifecyclePolicy — a mutating action.
// ponytail: createPromptPanel has no pre-fill support in this codebase yet,
// so the current policy (already shown on Config) isn't pasted in for editing.
func (gui *Gui) handleECREditLifecyclePolicy(repo *aws.ECRRepository) error {
	prompt := fmt.Sprintf("Lifecycle policy JSON for %s", repo.Name)
	return gui.createPromptPanel(prompt, func(g *gocui.Gui, v *gocui.View) error {
		policyText := gui.trimmedContent(v)
		if policyText == "" {
			return nil
		}
		return gui.createConfirmationPanel("Save lifecycle policy", fmt.Sprintf("Apply this lifecycle policy to %s?", repo.Name), func(g *gocui.Gui, v *gocui.View) error {
			return gui.WithWaitingStatus("saving lifecycle policy", func() error {
				ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				defer cancel()
				return gui.Client.PutECRLifecyclePolicy(ctx, repo.Name, policyText)
			})
		}, nil)
	})
}

// handleECRPreviewLifecyclePolicy dry-runs the repository's CURRENT saved
// policy. StartLifecyclePolicyPreview mutates nothing, so this needs no
// confirmation gate — just shows the would-be-expired images in a popup.
func (gui *Gui) handleECRPreviewLifecyclePolicy(repo *aws.ECRRepository) error {
	if repo.LifecyclePolicy == "" {
		return gui.createErrorPanel(fmt.Sprintf("%s has no lifecycle policy to preview", repo.Name))
	}

	return gui.WithWaitingStatus("previewing lifecycle policy", func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		preview, err := gui.Client.PreviewLifecyclePolicy(ctx, repo.Name, "")
		if err != nil {
			return err
		}

		gui.g.Update(func(g *gocui.Gui) error {
			return gui.createConfirmationPanel("Lifecycle Policy Preview", formatECRLifecyclePolicyPreview(preview), nil, nil)
		})
		return nil
	})
}

func formatECRLifecyclePolicyPreview(preview *aws.ECRLifecyclePolicyPreview) string {
	out := fmt.Sprintf("Status: %s\nImages that would expire: %d\n", preview.Status, preview.ExpiringImageCount)
	if len(preview.ExpiringImages) == 0 {
		return out
	}
	out += "\n"
	for _, img := range preview.ExpiringImages {
		tag := "(untagged)"
		if len(img.Tags) > 0 {
			tag = strings.Join(img.Tags, ", ")
		}
		out += fmt.Sprintf("  %s  %s\n", tag, shortDigest(img.Digest))
	}
	return out
}

// handleECRDeleteImage fetches images off the UI thread first (the image list
// isn't on the flat repo row) then shows a picker; each delete is
// confirmation-gated red. Popup creation from the WithWaitingStatus goroutine
// is wrapped in g.Update (s4-ec2-parity-mediumb lesson: gocui view mutation
// needs to happen back on the UI thread).
func (gui *Gui) handleECRDeleteImage(repo *aws.ECRRepository) error {
	return gui.WithWaitingStatus("loading images", func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		images, err := gui.Client.ListECRImages(ctx, repo.Name)
		if err != nil {
			return err
		}
		if len(images) == 0 {
			return gui.createErrorPanel(fmt.Sprintf("%s has no images", repo.Name))
		}

		gui.g.Update(func(g *gocui.Gui) error {
			items := make([]*types.MenuItem, len(images))
			for i, img := range images {
				image := img
				items[i] = &types.MenuItem{
					Label: ecrImageLabel(image),
					OnPress: func() error {
						return gui.createConfirmationPanel("Delete image", ecrDeleteImagePrompt(repo.Name, image), func(g *gocui.Gui, v *gocui.View) error {
							return gui.WithWaitingStatus("deleting image", func() error {
								ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
								defer cancel()
								return gui.Client.DeleteECRImage(ctx, repo.Name, image.Digest)
							})
						}, nil)
					},
				}
			}
			return gui.Menu(CreateMenuOptions{Title: "Delete image — choose one", Items: items})
		})
		return nil
	})
}

func ecrImageLabel(image aws.ECRImage) string {
	tag := "(untagged)"
	if len(image.Tags) > 0 {
		tag = strings.Join(image.Tags, ", ")
	}
	return fmt.Sprintf("%s (%s)", tag, shortDigest(image.Digest))
}

func ecrDeleteImagePrompt(repoName string, image aws.ECRImage) string {
	prompt := fmt.Sprintf("Delete %s/%s? This cannot be undone.", repoName, ecrImageLabel(image))
	return color.New(color.FgRed).SprintFunc()(prompt)
}

// handleECRDeleteRepository checks whether the repository holds any images
// first (off the UI thread) so the confirmation prompt can warn about
// force-delete before the user commits (contract §2.14).
func (gui *Gui) handleECRDeleteRepository(repo *aws.ECRRepository) error {
	return gui.WithWaitingStatus("checking repository", func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		images, err := gui.Client.ListECRImages(ctx, repo.Name)
		if err != nil {
			return err
		}
		force := len(images) > 0

		gui.g.Update(func(g *gocui.Gui) error {
			return gui.createConfirmationPanel("Delete repository", ecrDeleteRepositoryPrompt(repo.Name, len(images)), func(g *gocui.Gui, v *gocui.View) error {
				return gui.WithWaitingStatus("deleting repository", func() error {
					ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
					defer cancel()
					return gui.Client.DeleteECRRepository(ctx, repo.Name, force)
				})
			}, nil)
		})
		return nil
	})
}

func ecrDeleteRepositoryPrompt(repoName string, imageCount int) string {
	prompt := fmt.Sprintf("Delete repository %s? This cannot be undone.", repoName)
	if imageCount > 0 {
		prompt = fmt.Sprintf("Delete repository %s AND force-delete its %d image(s)? This cannot be undone.", repoName, imageCount)
	}
	return color.New(color.FgRed).SprintFunc()(prompt)
}

// handleECRToggleTagMutability toggles image tag mutability (MUTABLE ↔ IMMUTABLE).
func (gui *Gui) handleECRToggleTagMutability(repo *aws.ECRRepository) error {
	immutable := repo.TagMutability != "IMMUTABLE"
	action := "disable"
	if immutable {
		action = "enable"
	}
	return gui.createConfirmationPanel("Toggle tag immutability", fmt.Sprintf("%s tag immutability for %s?", strings.Title(action), repo.Name), func(g *gocui.Gui, v *gocui.View) error {
		return gui.WithWaitingStatus("updating tag mutability", func() error {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			return gui.Client.SetImageTagMutability(ctx, repo.Name, immutable)
		})
	}, nil)
}

// handleECRToggleScanOnPush toggles scan-on-push for the repository.
func (gui *Gui) handleECRToggleScanOnPush(repo *aws.ECRRepository) error {
	enable := !repo.ScanOnPush
	action := "disable"
	if enable {
		action = "enable"
	}
	return gui.createConfirmationPanel("Toggle scan-on-push", fmt.Sprintf("%s scan-on-push for %s?", strings.Title(action), repo.Name), func(g *gocui.Gui, v *gocui.View) error {
		return gui.WithWaitingStatus("updating scan-on-push", func() error {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			return gui.Client.SetScanOnPush(ctx, repo.Name, enable)
		})
	}, nil)
}
