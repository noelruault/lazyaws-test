// focus.go — the lazyaws port of lazydocker's pkg/gui/focus.go (MIT, © 2018 Jesse Duffield).
// This ticket (s2-gui-focus-viewhelpersa) ports the ACYCLIC view-name + view-stack helpers.
// The focus-switching cluster (switchFocus/returnFocus/newLineFocused) is a call-graph SCC with filtering + popups and lands in s2-gui-focus-viewhelpersb.
//
// Upstream scatters sideViewNames/popupViewNames/initiallyFocusedViewName across arrangement.go/views.go/gui.go; our staged split lands them HERE (arrangement must not redefine them).
package ui

import (
	"github.com/jesseduffield/gocui"
	"github.com/samber/lo"
)

// sideViewNames returns the 7 side-panel view names, top to bottom.
// ponytail: fixed list until s2-gui-focus-viewhelpersb adds allSidePanels(); then filter out hidden panels (lo.Filter on !panel.IsHidden()) so nextView/previousView skip hidden ones.
func (gui *Gui) sideViewNames() []string {
	return []string{"profile", "ecs", "ec2", "s3", "eks", "ecr", "secrets"}
}

// popupViewNames returns the names of the popup views (drawn over everything, manually positioned).
func (gui *Gui) popupViewNames() []string {
	return []string{"confirmation", "menu"}
}

// initiallyFocusedViewName is the view focused on startup and the fallback when the view stack is empty. lazyaws always starts on the profile panel (upstream picks services/containers by project scope; we have no such concept).
func (gui *Gui) initiallyFocusedViewName() string {
	return "profile"
}

// isPopupPanel reports whether viewName is one of the popup views.
func (gui *Gui) isPopupPanel(viewName string) bool {
	return lo.Contains(gui.popupViewNames(), viewName)
}

// popupPanelFocused reports whether the currently-focused view is a popup.
func (gui *Gui) popupPanelFocused() bool {
	return gui.isPopupPanel(gui.currentViewName())
}

// pushView pushes a view onto the focus stack. Not to be called directly; use switchFocus (s2-gui-focus-viewhelpersb).
func (gui *Gui) pushView(name string) {
	// No matter what view we're pushing, first remove all popup panels from the stack
	// (unless it's the filter view — we may be searching the menu panel).
	if name != "filter" {
		gui.State.ViewStack = lo.Filter(gui.State.ViewStack, func(viewName string, _ int) bool {
			return !gui.isPopupPanel(viewName)
		})
	}

	// If we're pushing a side panel, we remove all other panels.
	if lo.Contains(gui.sideViewNames(), name) {
		gui.State.ViewStack = []string{}
	}

	// If we're pushing a panel that's already in the stack, we remove it first.
	gui.State.ViewStack = lo.Filter(gui.State.ViewStack, func(viewName string, _ int) bool {
		return viewName != name
	})

	gui.State.ViewStack = append(gui.State.ViewStack, name)
}

// removeViewFromStack removes a view from the focus stack.
func (gui *Gui) removeViewFromStack(view *gocui.View) {
	gui.Mutexes.ViewStackMutex.Lock()
	defer gui.Mutexes.ViewStackMutex.Unlock()

	gui.State.ViewStack = lo.Filter(gui.State.ViewStack, func(viewName string, _ int) bool {
		return viewName != view.Name()
	})
}

// currentStaticViewName returns the top non-popup view in the stack.
func (gui *Gui) currentStaticViewName() string {
	gui.Mutexes.ViewStackMutex.Lock()
	defer gui.Mutexes.ViewStackMutex.Unlock()

	for i := len(gui.State.ViewStack) - 1; i >= 0; i-- {
		if !lo.Contains(gui.popupViewNames(), gui.State.ViewStack[i]) {
			return gui.State.ViewStack[i]
		}
	}

	return gui.initiallyFocusedViewName()
}

// currentSideViewName returns the top side view in the stack.
func (gui *Gui) currentSideViewName() string {
	gui.Mutexes.ViewStackMutex.Lock()
	defer gui.Mutexes.ViewStackMutex.Unlock()

	// we expect a side window somewhere in the stack, so search from top to bottom
	for idx := range gui.State.ViewStack {
		reversedIdx := len(gui.State.ViewStack) - 1 - idx
		viewName := gui.State.ViewStack[reversedIdx]
		if lo.Contains(gui.sideViewNames(), viewName) {
			return viewName
		}
	}

	return gui.initiallyFocusedViewName()
}
