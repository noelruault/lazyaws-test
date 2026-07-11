package ui

import (
	"testing"

	"github.com/jesseduffield/gocui"

	"github.com/noelruault/lazyaws/config"
)

// TestGuiHeadlessSmoke creates a full Gui using gocui's headless mode, asserts no panic and all 7 side panels exist with the right view names.
func TestGuiHeadlessSmoke(t *testing.T) {
	g, err := gocui.NewGui(gocui.NewGuiOpts{
		Headless: true,
	})
	if err != nil {
		t.Fatalf("NewGui failed: %v", err)
	}
	defer g.Close()

	cfg := &config.Config{
		User: config.UserConfig{
			Gui: config.GuiConfig{},
		},
	}

	gui, err := NewGui(cfg, nil, make(chan error, 1))
	if err != nil {
		t.Fatalf("NewGui failed: %v", err)
	}

	gui.g = g

	if err := gui.createAllViews(); err != nil {
		t.Fatalf("createAllViews failed: %v", err)
	}

	gui.setPanels()

	if err := gui.keybindings(g); err != nil {
		t.Fatalf("keybindings failed: %v", err)
	}

	// Assert all 7 side panels exist with the right names.
	sidePanelNames := []string{"profile", "ecs", "ec2", "s3", "eks", "ecr", "secrets"}
	for _, name := range sidePanelNames {
		view, err := g.View(name)
		if err != nil {
			t.Errorf("View %q does not exist: %v", name, err)
		}
		if view == nil {
			t.Errorf("View %q is nil", name)
		}
	}

	// Assert the side panels are wired correctly in the Gui.
	allSidePanels := gui.allSidePanels()
	if len(allSidePanels) != 7 {
		t.Errorf("expected 7 side panels, got %d", len(allSidePanels))
	}

	expectedNames := map[string]bool{
		"profile": true,
		"ecs":     true,
		"ec2":     true,
		"s3":      true,
		"eks":     true,
		"ecr":     true,
		"secrets": true,
	}

	for _, panel := range allSidePanels {
		name := panel.GetView().Name()
		if !expectedNames[name] {
			t.Errorf("unexpected side panel name: %q", name)
		}
		delete(expectedNames, name)
	}

	if len(expectedNames) > 0 {
		t.Errorf("missing side panels: %v", expectedNames)
	}
}

// TestNewGuiPanelThrottlesCoverAllReloaders guards refreshFocusedPanel's ("r" key) per-panel throttle lookup: every panelReloaders() entry needs a matching panelThrottles entry or the "r" key silently no-ops for that panel.
func TestNewGuiPanelThrottlesCoverAllReloaders(t *testing.T) {
	cfg := &config.Config{User: config.UserConfig{Gui: config.GuiConfig{}}}

	gui, err := NewGui(cfg, nil, make(chan error, 1))
	if err != nil {
		t.Fatalf("NewGui failed: %v", err)
	}

	for name := range gui.panelReloaders() {
		if gui.panelThrottles[name] == nil {
			t.Errorf("panelThrottles missing entry for panel %q", name)
		}
	}
	if len(gui.panelThrottles) != len(gui.panelReloaders()) {
		t.Errorf("panelThrottles has %d entries, want %d (one per panelReloaders key)", len(gui.panelThrottles), len(gui.panelReloaders()))
	}
}
