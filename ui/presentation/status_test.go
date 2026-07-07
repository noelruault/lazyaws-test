package presentation

import (
	"testing"

	"github.com/noelruault/lazyaws/ui/utils"
)

// Decolorise so assertions hold whether or not fatih/color is active in the test environment — we care about the glyph/word chosen, not the ANSI wrapper.
func TestStatusCell(t *testing.T) {
	cases := []struct {
		raw   string
		style StatusStyle
		want  string
	}{
		{"running", StatusStyleIcon, "▶"},
		{"ACTIVE", StatusStyleShort, "R"},           // ECS synonym, case-insensitive
		{"available", StatusStyleLong, "available"}, // RDS synonym, raw word
		{"stopped", StatusStyleShort, "X"},
		{"PROVISIONING", StatusStyleIcon, "⟳"},
		{"DRAINING", StatusStyleShort, "S"},
		{"unhealthy", StatusStyleShort, "F"},
		{"weird-state", StatusStyleShort, "?"}, // unknown -> fallback
		{"weird-state", StatusStyleLong, "weird-state"},
	}
	for _, c := range cases {
		if got := utils.Decolorise(StatusCell(c.raw, c.style)); got != c.want {
			t.Errorf("StatusCell(%q, %q) = %q, want %q", c.raw, c.style, got, c.want)
		}
	}
}
