package ui

import (
	"strings"
	"testing"

	"github.com/noelruault/lazyaws/apps/aws"
)

func TestEC2TerminateConfirmationPromptShowsNameAndID(t *testing.T) {
	inst := &aws.Instance{ID: "i-0123456789abcdef0", Name: "web-1"}
	prompt := ec2TerminateConfirmationPrompt(inst)
	if !strings.Contains(prompt, inst.Name) || !strings.Contains(prompt, inst.ID) {
		t.Errorf("ec2TerminateConfirmationPrompt(%+v) = %q, want it to contain both name and id", inst, prompt)
	}
}

func TestEC2TerminateConfirmationPromptFallsBackWhenUnnamed(t *testing.T) {
	inst := &aws.Instance{ID: "i-0123456789abcdef0"}
	prompt := ec2TerminateConfirmationPrompt(inst)
	if !strings.Contains(prompt, "(unnamed)") || !strings.Contains(prompt, inst.ID) {
		t.Errorf("ec2TerminateConfirmationPrompt(%+v) = %q, want (unnamed) placeholder and id", inst, prompt)
	}
}
