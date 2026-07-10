// ec2_instance_connect.go — the EC2 panel's alternate connect path (contract
// §2.11 MEDIUM parity): EC2 Instance Connect pushes a short-lived SSH key
// (valid ~60s) to the instance instead of routing through the SSM agent,
// useful when that agent isn't installed. Shells out to ssh-keygen for the
// ephemeral keypair (avoids hand-rolling the OpenSSH wire format) and reuses
// the same suspend/resume subprocess pattern as SSM connect
// (ui/subprocess.go, ui/ec2_connect.go).
package ui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/jesseduffield/gocui"

	"github.com/noelruault/lazyaws/apps/aws"
)

// handleEC2InstanceConnect prompts for the SSH user, pushes an ephemeral key
// via EC2 Instance Connect, then opens an interactive ssh session.
func (gui *Gui) handleEC2InstanceConnect(inst *aws.Instance) error {
	host := ec2InstanceConnectHost(inst)
	if host == "" {
		return gui.createErrorPanel(fmt.Sprintf("instance %s has no reachable IP", inst.ID))
	}

	return gui.createPromptPanel(fmt.Sprintf("SSH user for %s (default: ec2-user)", inst.ID), func(g *gocui.Gui, v *gocui.View) error {
		user := ec2InstanceConnectUser(gui.trimmedContent(v))

		return gui.WithWaitingStatus("connecting via EC2 Instance Connect", func() error {
			keyDir, err := os.MkdirTemp("", "lazyaws-eic-*")
			if err != nil {
				return err
			}
			defer os.RemoveAll(keyDir)

			keyPath := keyDir + "/id_ed25519"
			if err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", keyPath).Run(); err != nil {
				return fmt.Errorf("failed to generate ephemeral SSH key: %w", err)
			}
			pubKey, err := os.ReadFile(keyPath + ".pub")
			if err != nil {
				return fmt.Errorf("failed to read ephemeral SSH public key: %w", err)
			}

			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			if err := gui.Client.SendSSHPublicKey(ctx, inst.ID, inst.AZ, user, strings.TrimSpace(string(pubKey))); err != nil {
				return err
			}

			return gui.runSubprocess(buildEC2InstanceConnectSSHCommand(keyPath, user, host))
		})
	})
}

// ec2InstanceConnectHost prefers the public IP (EC2 Instance Connect over the
// internet); falls back to the private IP for same-VPC use.
func ec2InstanceConnectHost(inst *aws.Instance) string {
	if inst.PublicIP != "" {
		return inst.PublicIP
	}
	return inst.PrivateIP
}

// ec2InstanceConnectUser defaults to "ec2-user" (Amazon Linux) when the
// prompt is left blank.
func ec2InstanceConnectUser(input string) string {
	user := strings.TrimSpace(input)
	if user == "" {
		return "ec2-user"
	}
	return user
}

// buildEC2InstanceConnectSSHCommand builds (never runs) the interactive ssh
// session using the freshly pushed ephemeral key.
func buildEC2InstanceConnectSSHCommand(keyPath, user, host string) *exec.Cmd {
	return exec.Command("ssh",
		"-i", keyPath,
		"-o", "StrictHostKeyChecking=accept-new",
		"-o", "IdentitiesOnly=yes",
		fmt.Sprintf("%s@%s", user, host),
	)
}
