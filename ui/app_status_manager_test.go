package ui

import "testing"

func TestStatusManagerStack(t *testing.T) {
	m := &statusManager{}
	if got := m.getStatusString(); got != "" {
		t.Fatalf("empty manager: got %q, want \"\"", got)
	}

	m.addWaitingStatus("first")
	m.addWaitingStatus("second")
	// Newest status is on top and rendered with a spinner frame appended.
	if got := m.getStatusString(); got[:len("second ")] != "second " {
		t.Fatalf("top status: got %q, want prefix %q", got, "second ")
	}

	// Re-adding an existing name dedups (removeStatus then prepend), so it moves to the top.
	m.addWaitingStatus("first")
	if got := m.getStatusString(); got[:len("first ")] != "first " {
		t.Fatalf("re-added status not on top: got %q", got)
	}
	if len(m.statuses) != 2 {
		t.Fatalf("re-add duplicated instead of dedup: len=%d, want 2", len(m.statuses))
	}

	m.removeStatus("first")
	m.removeStatus("second")
	if got := m.getStatusString(); got != "" {
		t.Fatalf("after removing all: got %q, want \"\"", got)
	}
}
