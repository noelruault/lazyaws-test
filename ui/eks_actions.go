// eks_actions.go — the EKS panel's `m` actions menu (contract §2.13 MEDIUM
// parity): a guarded, multi-step cluster version upgrade. High blast-radius
// (cluster-wide, hard to reverse) — treated like EC2 Terminate, so it prompts
// for the target version THEN a red confirmation before mutating anything.
package ui

import (
	"context"
	"fmt"
	"time"

	"github.com/fatih/color"
	"github.com/jesseduffield/gocui"

	"github.com/noelruault/lazyaws/apps/aws"
	"github.com/noelruault/lazyaws/ui/types"
)

// handleEKSActionsMenu opens the `m` menu for the selected cluster.
func (gui *Gui) handleEKSActionsMenu(g *gocui.Gui, v *gocui.View) error {
	cluster, err := gui.Panels.EKS.GetSelectedItem()
	if err != nil {
		return nil
	}

	items := []*types.MenuItem{
		{Label: "Upgrade cluster version", OnPress: func() error { return gui.handleEKSUpgradeVersion(cluster) }},
	}

	return gui.Menu(CreateMenuOptions{Title: "EKS actions", Items: items})
}

// handleEKSUpgradeVersion prompts for the target Kubernetes version, then
// requires an explicit red confirmation before calling UpgradeClusterVersion —
// the extra step the contract calls for on a cluster-wide, hard-to-reverse action.
func (gui *Gui) handleEKSUpgradeVersion(cluster *aws.EKSCluster) error {
	return gui.createPromptPanel(fmt.Sprintf("Target Kubernetes version for %s (current: %s)", cluster.Name, cluster.Version), func(g *gocui.Gui, v *gocui.View) error {
		newVersion := gui.trimmedContent(v)
		if newVersion == "" || newVersion == cluster.Version {
			return nil
		}

		prompt := eksUpgradeConfirmationPrompt(cluster, newVersion)
		return gui.createConfirmationPanel("Upgrade cluster version", prompt, func(g *gocui.Gui, v *gocui.View) error {
			return gui.WithWaitingStatus("upgrading cluster version", func() error {
				ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				defer cancel()
				return gui.Client.UpgradeClusterVersion(ctx, cluster.Name, newVersion)
			})
		}, nil)
	})
}

// eksUpgradeConfirmationPrompt names the cluster, current version, and target
// version (contract: destructive/high-blast-radius confirmations must show
// exactly what's being changed) and colors the prompt red.
func eksUpgradeConfirmationPrompt(cluster *aws.EKSCluster, newVersion string) string {
	prompt := fmt.Sprintf("Upgrade %s from %s to %s? Node groups must match or the upgrade is blocked. This cannot be undone.", cluster.Name, cluster.Version, newVersion)
	return color.New(color.FgRed).SprintFunc()(prompt)
}
