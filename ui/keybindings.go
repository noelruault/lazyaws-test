// keybindings.go — the lazyaws port of lazydocker's pkg/gui/keybindings.go (MIT, © 2018
// Jesse Duffield). This is THE central keybinding table (AGENTS.md: centralized navigation
// — no ad-hoc key handling elsewhere). Per-panel bindings are appended here as their
// panels land (s3+); this ticket wires the global/generic bindings only.
package ui

import (
	"fmt"

	"github.com/jesseduffield/gocui"
)

// Binding maps a key (+ modifier) on a view to a handler. ViewName "" means global.
type Binding struct {
	ViewName    string
	Handler     func(*gocui.Gui, *gocui.View) error
	Key         interface{} // rune | gocui.Key
	Modifier    gocui.Modifier
	Description string
}

// GetKey renders the binding's key for display in the options bar / options menu.
func (b *Binding) GetKey() string {
	key := 0

	switch k := b.Key.(type) {
	case rune:
		key = int(k)
	case gocui.Key:
		key = int(k)
	}

	// Key codes below are this fork's tcell-derived values (gocui.KeyXxx), NOT
	// upstream lazydocker's termbox-based ones — verified against this pinned
	// gocui version, don't copy upstream's magic numbers here.
	switch key {
	case 27:
		return "esc"
	case 13:
		return "enter"
	case 32:
		return "space"
	case int(gocui.KeyArrowRight):
		return "►"
	case int(gocui.KeyArrowLeft):
		return "◄"
	case int(gocui.KeyArrowUp):
		return "▲"
	case int(gocui.KeyArrowDown):
		return "▼"
	case int(gocui.KeyPgup):
		return "PgUp"
	case int(gocui.KeyPgdn):
		return "PgDn"
	}

	return fmt.Sprintf("%c", key)
}

func (gui *Gui) quit(g *gocui.Gui, v *gocui.View) error {
	if gui.Config.User.ConfirmOnQuit {
		return gui.createConfirmationPanel("", "Are you sure you want to quit?", func(g *gocui.Gui, v *gocui.View) error {
			return gocui.ErrQuit
		}, nil)
	}
	return gocui.ErrQuit
}

// escape handles esc when there's only one view on the focus stack.
func (gui *Gui) escape() error {
	if gui.State.Filter.active {
		return gui.clearFilter()
	}
	return nil
}

// handleRefreshAll is the "R" global manual refresh (contract §2.17):
// reloads every side panel from AWS, throttled so a mashed key collapses
// into one reload per 50ms window.
func (gui *Gui) handleRefreshAll() error {
	gui.throttledRefresh.Trigger()
	return nil
}

// refreshFocusedPanel is the "r" manual refresh (contract §2.17): reloads
// just the currently focused side panel from AWS, throttled per-panel so a
// mashed key collapses into one reload per 50ms window (same as "R").
// No-op when a popup or the main panel has focus.
func (gui *Gui) refreshFocusedPanel() error {
	panel, ok := gui.currentSidePanel()
	if !ok {
		return nil
	}
	t, ok := gui.panelThrottles[panel.GetView().Name()]
	if !ok {
		return nil
	}
	t.Trigger()
	return nil
}

func wrappedHandler(f func() error) func(*gocui.Gui, *gocui.View) error {
	return func(g *gocui.Gui, v *gocui.View) error {
		return f()
	}
}

// GetInitialKeybindings returns every keybinding in the app, in the order they're
// checked. Grows as later tickets add per-panel bindings.
func (gui *Gui) GetInitialKeybindings() []*Binding {
	bindings := []*Binding{
		{ViewName: "", Key: gocui.KeyEsc, Handler: wrappedHandler(gui.escape)},
		{ViewName: "", Key: 'q', Handler: gui.quit},
		{ViewName: "", Key: gocui.KeyCtrlC, Handler: gui.quit},
		{ViewName: "", Key: gocui.KeyPgup, Handler: wrappedHandler(gui.scrollUpMain)},
		{ViewName: "", Key: gocui.KeyPgdn, Handler: wrappedHandler(gui.scrollDownMain)},
		{ViewName: "", Key: gocui.KeyCtrlU, Handler: wrappedHandler(gui.scrollUpMain)},
		{ViewName: "", Key: gocui.KeyCtrlD, Handler: wrappedHandler(gui.scrollDownMain)},
		{ViewName: "", Key: gocui.KeyEnd, Handler: gui.autoScrollMain},
		{ViewName: "", Key: gocui.KeyHome, Handler: gui.jumpToTopMain},
		{ViewName: "", Key: 'x', Handler: gui.handleCreateOptionsMenu},
		{ViewName: "", Key: '?', Handler: gui.handleCreateOptionsMenu},
		{ViewName: "", Key: 'R', Handler: wrappedHandler(gui.handleRefreshAll), Description: "refresh"},
		{ViewName: "", Key: 'r', Handler: wrappedHandler(gui.refreshFocusedPanel), Description: "refresh panel"},
		{ViewName: "", Key: '+', Handler: wrappedHandler(gui.nextScreenMode), Description: "next screen mode"},
		{ViewName: "", Key: '_', Handler: wrappedHandler(gui.prevScreenMode), Description: "previous screen mode"},
		{ViewName: "", Key: 'o', Handler: gui.handleOpenConfig, Description: "edit config"},

		{ViewName: "main", Key: gocui.KeyEsc, Handler: gui.handleMainEscape, Description: "return"},
		{ViewName: "main", Key: gocui.KeyArrowLeft, Handler: gui.scrollLeftMain},
		{ViewName: "main", Key: gocui.KeyArrowRight, Handler: gui.scrollRightMain},
		{ViewName: "main", Key: 'h', Handler: gui.scrollLeftMain},
		{ViewName: "main", Key: 'l', Handler: gui.scrollRightMain},
		{ViewName: "main", Key: gocui.KeyEnter, Handler: wrappedHandler(gui.handleMainEnter), Description: "select"},
		{ViewName: "main", Key: 'm', Handler: wrappedHandler(gui.handleMainAction), Description: "object actions"},

		{ViewName: "filter", Key: gocui.KeyEnter, Handler: wrappedHandler(gui.commitFilter)},
		{ViewName: "filter", Key: gocui.KeyEsc, Handler: wrappedHandler(gui.escapeFilterPrompt)},

		{ViewName: "menu", Key: gocui.KeyEsc, Handler: wrappedHandler(gui.handleMenuClose)},
		{ViewName: "menu", Key: 'q', Handler: wrappedHandler(gui.handleMenuClose)},
		{ViewName: "menu", Key: ' ', Handler: wrappedHandler(gui.handleMenuPress)},
		{ViewName: "menu", Key: gocui.KeyEnter, Handler: wrappedHandler(gui.handleMenuPress)},
		{ViewName: "menu", Key: 'y', Handler: wrappedHandler(gui.handleMenuPress)},
	}

	// panel-jump digits match the [N] TitlePrefix baked into views.go's
	// createAllViews (1=Profile, 2=ECS, 3=EC2, 4=S3, 5=EKS, 6=ECR, 7=Secrets).
	bindings = append(bindings,
		&Binding{Key: '1', Handler: gui.handleGoTo(gui.Views.Profile), Description: "focus profile panel"},
		&Binding{Key: '2', Handler: gui.handleGoTo(gui.Views.ECS), Description: "focus ecs panel"},
		&Binding{Key: '3', Handler: gui.handleGoTo(gui.Views.EC2), Description: "focus ec2 panel"},
		&Binding{Key: '4', Handler: gui.handleGoTo(gui.Views.S3), Description: "focus s3 panel"},
		&Binding{Key: '5', Handler: gui.handleGoTo(gui.Views.EKS), Description: "focus eks panel"},
		&Binding{Key: '6', Handler: gui.handleGoTo(gui.Views.ECR), Description: "focus ecr panel"},
		&Binding{Key: '7', Handler: gui.handleGoTo(gui.Views.Secrets), Description: "focus secrets panel"},
	)

	// side-panel nav: left/right, h/l, tab/backtab all cycle focus between side panels.
	for _, panel := range gui.allSidePanels() {
		name := panel.GetView().Name()
		bindings = append(bindings,
			&Binding{ViewName: name, Key: gocui.KeyArrowLeft, Handler: gui.previousView},
			&Binding{ViewName: name, Key: gocui.KeyArrowRight, Handler: gui.nextView},
			&Binding{ViewName: name, Key: 'h', Handler: gui.previousView},
			&Binding{ViewName: name, Key: 'l', Handler: gui.nextView},
			&Binding{ViewName: name, Key: gocui.KeyTab, Handler: gui.nextView},
			&Binding{ViewName: name, Key: gocui.KeyBacktab, Handler: gui.previousView},
		)
	}

	setUpDownClickBindings := func(viewName string, onUp, onDown, onClick func() error) {
		bindings = append(bindings,
			&Binding{ViewName: viewName, Key: 'k', Handler: wrappedHandler(onUp)},
			&Binding{ViewName: viewName, Key: gocui.KeyArrowUp, Handler: wrappedHandler(onUp)},
			&Binding{ViewName: viewName, Key: gocui.MouseWheelUp, Handler: wrappedHandler(onUp)},
			&Binding{ViewName: viewName, Key: 'j', Handler: wrappedHandler(onDown)},
			&Binding{ViewName: viewName, Key: gocui.KeyArrowDown, Handler: wrappedHandler(onDown)},
			&Binding{ViewName: viewName, Key: gocui.MouseWheelDown, Handler: wrappedHandler(onDown)},
			&Binding{ViewName: viewName, Key: gocui.MouseLeft, Handler: wrappedHandler(onClick)},
		)
	}

	for _, panel := range gui.allListPanels() {
		setUpDownClickBindings(panel.GetView().Name(), panel.HandlePrevLine, panel.HandleNextLine, panel.HandleClick)
	}
	setUpDownClickBindings("main", gui.handleMainUp, gui.handleMainDown, gui.handleMainClick)

	// profile-panel enter is overridden to switch profile instead of focusing the
	// main panel; ecs-panel enter/esc drill instead of focusing main/escaping.
	// Registered ahead of the generic side-panel loop below so they match first
	// (execKeybindings returns on the first view-matching binding).
	bindings = append(bindings,
		&Binding{ViewName: "profile", Key: gocui.KeyEnter, Handler: gui.handleProfileSwitch, Description: "switch profile"},
		&Binding{ViewName: "ecs", Key: gocui.KeyEnter, Handler: gui.handleECSDrillDown, Description: "drill down"},
		&Binding{ViewName: "ecs", Key: gocui.KeyEsc, Handler: gui.handleECSEscape, Description: "drill up"},
		&Binding{ViewName: "ecs", Key: 'e', Handler: gui.handleECSExec, Description: "exec into container"},
		&Binding{ViewName: "ec2", Key: 'm', Handler: gui.handleEC2ActionsMenu, Description: "actions menu"},
		&Binding{ViewName: "ec2", Key: 'c', Handler: gui.handleEC2Connect, Description: "connect via SSM"},
		&Binding{ViewName: "s3", Key: 'm', Handler: gui.handleS3ActionsMenu, Description: "actions menu"},
		&Binding{ViewName: "eks", Key: 'm', Handler: gui.handleEKSActionsMenu, Description: "actions menu"},
		&Binding{ViewName: "ecr", Key: 'm', Handler: gui.handleECRActionsMenu, Description: "actions menu"},
		&Binding{ViewName: "secrets", Key: 'm', Handler: gui.handleSecretsActionsMenu, Description: "actions menu"},
		&Binding{ViewName: "secrets", Key: 'v', Handler: gui.handleSecretsToggleReveal, Description: "reveal/mask value"},
		&Binding{ViewName: "secrets", Key: 'd', Handler: gui.handleSecretsToggleDeleted, Description: "toggle deleted secrets"},
	)

	for _, panel := range gui.allSidePanels() {
		name := panel.GetView().Name()
		bindings = append(bindings,
			&Binding{ViewName: name, Key: gocui.KeyEnter, Handler: gui.handleEnterMain, Description: "focus main panel"},
			&Binding{ViewName: name, Key: '[', Handler: wrappedHandler(panel.HandlePrevMainTab), Description: "previous tab"},
			&Binding{ViewName: name, Key: ']', Handler: wrappedHandler(panel.HandleNextMainTab), Description: "next tab"},
		)
	}

	for _, panel := range gui.allListPanels() {
		if !panel.IsFilterDisabled() {
			bindings = append(bindings, &Binding{
				ViewName: panel.GetView().Name(), Key: '/', Handler: wrappedHandler(gui.handleOpenFilter), Description: "filter",
			})
		}
	}

	return bindings
}

// keybindings registers every binding from GetInitialKeybindings, plus the main-view
// tab-click binding.
func (gui *Gui) keybindings(g *gocui.Gui) error {
	for _, binding := range gui.GetInitialKeybindings() {
		if err := g.SetKeybinding(binding.ViewName, binding.Key, binding.Modifier, binding.Handler); err != nil {
			return err
		}
	}

	return g.SetTabClickBinding("main", gui.onMainTabClick)
}
