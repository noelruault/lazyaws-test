// ec2_actions.go — the EC2 panel's `m` actions menu (contract §2.11): Start /
// Stop / Reboot / Terminate plus the HIGH-parity Change instance type and
// Termination protection toggle. All mutations live behind this one menu key
// (not per-action letters) to avoid collisions with panel nav (contract's call).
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

// handleEC2ActionsMenu opens the `m` menu for the selected instance.
func (gui *Gui) handleEC2ActionsMenu(g *gocui.Gui, v *gocui.View) error {
	inst, err := gui.Panels.EC2.GetSelectedItem()
	if err != nil {
		return nil
	}

	items := []*types.MenuItem{
		{Label: "Start", OnPress: func() error { return gui.ec2SimpleAction("starting instance", inst.ID, gui.Client.StartInstance) }},
		{Label: "Stop", OnPress: func() error { return gui.ec2SimpleAction("stopping instance", inst.ID, gui.Client.StopInstance) }},
		{Label: "Reboot", OnPress: func() error { return gui.ec2SimpleAction("rebooting instance", inst.ID, gui.Client.RebootInstance) }},
		{
			Label: "Terminate",
			OnPress: func() error {
				return gui.createConfirmationPanel("Terminate instance", ec2TerminateConfirmationPrompt(inst), func(g *gocui.Gui, v *gocui.View) error {
					return gui.ec2SimpleAction("terminating instance", inst.ID, gui.Client.TerminateInstance)
				}, nil)
			},
		},
		{Label: "Change instance type", OnPress: func() error { return gui.handleEC2ChangeInstanceType(inst) }},
		{Label: "Create image", OnPress: func() error { return gui.handleEC2CreateImage(inst) }},
		{Label: "Create snapshot", OnPress: func() error { return gui.handleEC2CreateSnapshot(inst) }},
		{Label: "Manage Elastic IPs", OnPress: func() error { return gui.handleEC2ManageEIPs(inst) }},
		{Label: "View/edit user data", OnPress: func() error { return gui.handleEC2ViewEditUserData(inst) }},
		{Label: "Connect via EC2 Instance Connect", OnPress: func() error { return gui.handleEC2InstanceConnect(inst) }},
		{Label: "Toggle termination protection", OnPress: func() error { return gui.handleEC2ToggleTerminationProtection(inst) }},
	}

	return gui.Menu(CreateMenuOptions{Title: "EC2 actions", Items: items})
}

// ec2TerminateConfirmationPrompt names both the instance name and id (contract:
// destructive confirmations must show both) and colors the prompt red.
func ec2TerminateConfirmationPrompt(inst *aws.Instance) string {
	name := inst.Name
	if name == "" {
		name = "(unnamed)"
	}
	prompt := fmt.Sprintf("Terminate %s (%s)? This cannot be undone.", name, inst.ID)
	return color.New(color.FgRed).SprintFunc()(prompt)
}

// ec2SimpleAction wraps a Start/Stop/Reboot/Terminate call in WithWaitingStatus;
// the resulting state change shows up on the next manual/auto refresh (s6-refresh-strategy),
// not reloaded here — AWS state transitions aren't instantaneous anyway.
func (gui *Gui) ec2SimpleAction(waitingName, instanceID string, action func(context.Context, string) error) error {
	return gui.WithWaitingStatus(waitingName, func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		return action(ctx, instanceID)
	})
}

// handleEC2ChangeInstanceType prompts for the new type, then runs the
// stop->modify->start sequence off the UI thread (it can take minutes).
func (gui *Gui) handleEC2ChangeInstanceType(inst *aws.Instance) error {
	return gui.createPromptPanel(fmt.Sprintf("New instance type for %s (current: %s)", inst.ID, inst.InstanceType), func(g *gocui.Gui, v *gocui.View) error {
		newType := gui.trimmedContent(v)
		if newType == "" || newType == inst.InstanceType {
			return nil
		}
		return gui.WithWaitingStatus("changing instance type", func() error {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			defer cancel()
			return gui.Client.ChangeInstanceType(ctx, inst.ID, newType)
		})
	})
}

// handleEC2ToggleTerminationProtection reads the current attribute then flips
// it, both off the UI thread — reading it synchronously when building the menu
// would be a sync AWS call inside a handler, which the contract forbids.
func (gui *Gui) handleEC2ToggleTerminationProtection(inst *aws.Instance) error {
	return gui.WithWaitingStatus("toggling termination protection", func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		enabled, err := gui.Client.GetInstanceTerminationProtection(ctx, inst.ID)
		if err != nil {
			return err
		}
		return gui.Client.SetInstanceTerminationProtection(ctx, inst.ID, !enabled)
	})
}

// handleEC2CreateImage prompts for an image name, then creates an AMI from the
// selected instance off the UI thread via WithWaitingStatus.
func (gui *Gui) handleEC2CreateImage(inst *aws.Instance) error {
	return gui.createPromptPanel(fmt.Sprintf("Image name for %s", inst.ID), func(g *gocui.Gui, v *gocui.View) error {
		imageName := gui.trimmedContent(v)
		if imageName == "" {
			return nil
		}
		return gui.WithWaitingStatus("creating image", func() error {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			defer cancel()
			_, err := gui.Client.CreateImageFromInstance(ctx, inst.ID, imageName)
			return err
		})
	})
}

// handleEC2CreateSnapshot creates an EBS snapshot from the selected instance's
// attached volume(s). The volumes aren't known synchronously (they live on
// InstanceDetails, not the flat Instance row shown in the panel), so this
// fetches them off the UI thread first; a device picker only appears when more
// than one volume is attached.
func (gui *Gui) handleEC2CreateSnapshot(inst *aws.Instance) error {
	return gui.WithWaitingStatus("preparing snapshot", func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		details, err := gui.Client.GetInstanceDetails(ctx, inst.ID)
		if err != nil {
			return err
		}

		devices := ec2VolumeDevices(details.BlockDevices)
		if len(devices) == 0 {
			return fmt.Errorf("instance %s has no EBS volumes", inst.ID)
		}
		if len(devices) == 1 {
			return gui.createEC2VolumeSnapshot(devices[0])
		}

		gui.g.Update(func(g *gocui.Gui) error {
			items := make([]*types.MenuItem, len(devices))
			for i, d := range devices {
				items[i] = &types.MenuItem{
					Label:   fmt.Sprintf("%s (%s)", d.DeviceName, d.VolumeID),
					OnPress: func() error { return gui.createEC2VolumeSnapshot(d) },
				}
			}
			return gui.Menu(CreateMenuOptions{Title: "Create snapshot — choose volume", Items: items})
		})
		return nil
	})
}

// ec2VolumeDevices filters out block devices with no attached EBS volume
// (e.g. instance-store devices show up with an empty VolumeID).
func ec2VolumeDevices(devices []aws.BlockDevice) []aws.BlockDevice {
	out := make([]aws.BlockDevice, 0, len(devices))
	for _, d := range devices {
		if d.VolumeID != "" {
			out = append(out, d)
		}
	}
	return out
}

// createEC2VolumeSnapshot runs the actual CreateSnapshot call off the UI thread.
func (gui *Gui) createEC2VolumeSnapshot(device aws.BlockDevice) error {
	return gui.WithWaitingStatus("creating snapshot of "+device.DeviceName, func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_, err := gui.Client.CreateVolumeSnapshot(ctx, device.VolumeID, "lazyaws snapshot of "+device.DeviceName)
		return err
	})
}

// handleEC2ManageEIPs fetches the current EIPs for the instance and shows
// options to disassociate existing ones.
func (gui *Gui) handleEC2ManageEIPs(inst *aws.Instance) error {
	return gui.WithWaitingStatus("fetching elastic IPs", func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		details, err := gui.Client.GetInstanceDetails(ctx, inst.ID)
		if err != nil {
			return err
		}

		gui.g.Update(func(g *gocui.Gui) error {
			items := []*types.MenuItem{
				{Label: "Associate EIP", OnPress: func() error { return gui.handleEC2AssociateEIP(inst) }},
			}

			for _, eip := range details.ElasticIPs {
				eipCopy := eip
				items = append(items, &types.MenuItem{
					Label:   fmt.Sprintf("Disassociate %s", eipCopy.PublicIP),
					OnPress: func() error { return gui.handleEC2DisassociateEIP(eipCopy) },
				})
			}

			return gui.Menu(CreateMenuOptions{Title: "Manage Elastic IPs", Items: items})
		})
		return nil
	})
}

// handleEC2AssociateEIP prompts for an allocation ID and associates it to the instance.
func (gui *Gui) handleEC2AssociateEIP(inst *aws.Instance) error {
	return gui.createPromptPanel("Allocation ID of EIP to associate", func(g *gocui.Gui, v *gocui.View) error {
		allocID := gui.trimmedContent(v)
		if allocID == "" {
			return nil
		}
		return gui.WithWaitingStatus("associating EIP", func() error {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			return gui.Client.AssociateElasticIP(ctx, inst.ID, allocID)
		})
	})
}

// handleEC2DisassociateEIP disassociates an EIP from its association.
func (gui *Gui) handleEC2DisassociateEIP(eip aws.ElasticIP) error {
	return gui.createConfirmationPanel("Disassociate EIP", fmt.Sprintf("Remove %s from this instance?", eip.PublicIP), func(g *gocui.Gui, v *gocui.View) error {
		return gui.WithWaitingStatus("disassociating EIP", func() error {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			return gui.Client.DisassociateElasticIP(ctx, eip.AssociationID)
		})
	}, nil)
}

// handleEC2ViewEditUserData fetches and displays the user data script.
// If the instance is stopped, also allows editing via a prompt.
func (gui *Gui) handleEC2ViewEditUserData(inst *aws.Instance) error {
	return gui.WithWaitingStatus("fetching user data", func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		userData, err := gui.Client.GetInstanceUserData(ctx, inst.ID)
		if err != nil {
			return err
		}

		// Display in confirmation panel (read-only view, always available)
		title := "User data for " + inst.ID
		onConfirm := func(g *gocui.Gui, v *gocui.View) error { return nil }

		// If stopped, allow editing
		var onCancel func(*gocui.Gui, *gocui.View) error
		if inst.State == "stopped" {
			onCancel = func(g *gocui.Gui, v *gocui.View) error {
				return gui.createPromptPanel("Edit user data (base64 or plaintext)", func(g *gocui.Gui, v *gocui.View) error {
					newUserData := gui.trimmedContent(v)
					if newUserData == "" || newUserData == userData {
						return nil
					}
					return gui.WithWaitingStatus("setting user data", func() error {
						ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
						defer cancel()
						return gui.Client.SetInstanceUserData(ctx, inst.ID, newUserData)
					})
				})
			}
		}

		return gui.createConfirmationPanel(title, userData, onConfirm, onCancel)
	})
}
