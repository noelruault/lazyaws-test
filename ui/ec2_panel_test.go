package ui

import (
	"strings"
	"testing"

	"github.com/noelruault/lazyaws/apps/aws"
)

func TestFormatByteCount(t *testing.T) {
	cases := []struct {
		bytes float64
		want  string
	}{
		{0, "0 B"},
		{512, "512 B"},
		{1024, "1.0 KiB"},
		{1536, "1.5 KiB"},
		{1024 * 1024, "1.0 MiB"},
	}
	for _, tc := range cases {
		if got := formatByteCount(tc.bytes); got != tc.want {
			t.Errorf("formatByteCount(%v) = %q, want %q", tc.bytes, got, tc.want)
		}
	}
}

func TestFormatEC2StorageEmpty(t *testing.T) {
	if got := formatEC2Storage(nil); got != "no EBS volumes\n" {
		t.Errorf("formatEC2Storage(nil) = %q, want no-volumes message", got)
	}
}

func TestFormatEC2SecurityEmpty(t *testing.T) {
	if got := formatEC2Security(nil); got != "no security groups\n" {
		t.Errorf("formatEC2Security(nil) = %q, want no-groups message", got)
	}
}

func TestFormatEC2ConfigNilASG(t *testing.T) {
	d := &aws.InstanceDetails{Instance: aws.Instance{ID: "i-123", State: "running"}}
	out := formatEC2Config(d, nil)
	if !strings.Contains(out, "Auto Scaling Group:\nnone") {
		t.Errorf("formatEC2Config with nil ASG should report none, got: %q", out)
	}
}
