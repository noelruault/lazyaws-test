// ec2_connect.go — the EC2 panel's `c` connect action (contract §2.11):
// CheckSSMConnectivity, then an interactive `aws ssm start-session` as a
// subprocess (ui/subprocess.go), replacing LaunchSSMSession's
// open-a-terminal-emulator hack. LaunchSSMSession stays as a non-tty fallback
// for callers that can't suspend the current terminal.
package ui

import (
	"context"
	"fmt"
	"os/exec"
	"time"

	"github.com/jesseduffield/gocui"

	"github.com/noelruault/lazyaws/apps/aws"
)

// handleEC2Connect opens an SSM session to the selected instance.
func (gui *Gui) handleEC2Connect(g *gocui.Gui, v *gocui.View) error {
	inst, err := gui.Panels.EC2.GetSelectedItem()
	if err != nil {
		return nil
	}

	return gui.WithWaitingStatus("checking SSM connectivity", func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		status, err := gui.Client.CheckSSMConnectivity(ctx, inst.ID)
		if err != nil {
			return err
		}
		if err := ssmConnectivityError(inst.ID, status); err != nil {
			return err
		}

		return gui.runSubprocess(buildSSMSessionCommand(inst.ID, gui.Client.GetRegion()))
	})
}

// ssmConnectivityError reports why an instance can't be connected to, or nil
// if it's reachable via SSM.
func ssmConnectivityError(instanceID string, status *aws.SSMConnectionStatus) error {
	if status != nil && status.Connected {
		return nil
	}
	return fmt.Errorf("instance %s is not reachable via SSM (agent not connected)", instanceID)
}

// buildSSMSessionCommand builds (never runs) the interactive SSM session command.
func buildSSMSessionCommand(instanceID, region string) *exec.Cmd {
	return exec.Command("aws", "ssm", "start-session", "--target", instanceID, "--region", region)
}
