// Package ui is the lazyaws port of lazydocker's gocui TUI (MIT, © 2018 Jesse Duffield).
// gui.go holds the Gui type and its state; Run()/setPanels() land in s2-gui-core-viewsb.
package ui

import (
	"log/slog"
	"sync"
	"time"

	"github.com/jesseduffield/gocui"

	"github.com/noelruault/lazyaws/apps/aws"
	"github.com/noelruault/lazyaws/config"
	"github.com/noelruault/lazyaws/ui/panels"
	"github.com/noelruault/lazyaws/ui/tasks"
	"github.com/noelruault/lazyaws/ui/types"
)

// Gui wraps the gocui Gui object which handles rendering and events.
type Gui struct {
	g           *gocui.Gui
	Log         *slog.Logger
	State       guiState
	Config      *config.Config
	taskManager *tasks.TaskManager
	ErrorChan   chan error
	Views       Views

	// statusManager backs the appStatus spinner in the bottom line (WithWaitingStatus).
	statusManager *statusManager

	// Version is shown in the information view; injected by the bootstrap (s2-bootstrap-delete-old-ui) since the build-time string lives in package main.
	Version string

	// if we've suspended the gui (e.g. switched to a subprocess) we pause background refreshes so they don't fight the child process for the tty.
	PauseBackgroundThreads bool

	Mutexes

	Panels Panels

	// Client is the AWS client for the currently selected profile. Swapped wholesale on profile switch (see s2-profile-panel).
	Client *aws.Client

	// CurrentProfile is the name of the profile Client is currently connected as ("" before any successful switch).
	CurrentProfile string

	// Gen is bumped on every profile switch; every async completion handler checks msg.gen == gui.Gen before applying its result, so results from a superseded profile are dropped.
	Gen int

	// Profiles is the list of AWS profiles offered by the profile panel.
	Profiles []string

	// ecsDrill is the ECS panel's drill position (clusters -> services -> tasks).
	ecsDrill ecsDrillState

	// s3Objects is the S3 panel's Objects-tab position (prefix drill + cursor into the rendered listing).
	s3Objects s3ObjectsState

	// secretsReveal is the Secrets panel's Value-tab lazy-reveal flag (which secret, if any, is currently unmasked).
	secretsReveal secretsRevealState

	// secretsShowDeleted toggles whether to list deleted/scheduled-for-deletion secrets.
	secretsShowDeleted bool

	// throttledRefresh debounces refresh() so a burst of triggers (repeated R/r keypresses, a profile switch landing mid-refresh) collapses into one AWS reload per 50ms window (contract §2.17).
	throttledRefresh *throttle

	// panelThrottles gives refreshFocusedPanel (the "r" key) the same 50ms-burst-collapse behavior as throttledRefresh, one throttle per panelReloaders() entry so mashing "r" doesn't fire an unbounded goroutine per keypress.
	panelThrottles map[string]*throttle
}

// Panels holds one SideListPanel per side view, plus the menu popup.
type Panels struct {
	Profile *panels.SideListPanel[string]
	ECS     *panels.SideListPanel[*ecsRow]
	EC2     *panels.SideListPanel[*aws.Instance]
	S3      *panels.SideListPanel[*aws.Bucket]
	EKS     *panels.SideListPanel[*aws.EKSCluster]
	ECR     *panels.SideListPanel[*aws.ECRRepository]
	Secrets *panels.SideListPanel[*aws.SecretSummary]
	Menu    *panels.SideListPanel[*types.MenuItem]
}

type Mutexes struct {
	SubprocessMutex sync.Mutex
	ViewStackMutex  sync.Mutex
}

// mainPanelState.ObjectKey identifies the context currently rendered in the main panel (e.g. "ec2-<id>-logs"); when it changes we know to re-run the backing task. Set via ShouldRefresh (s2-gui-focus-viewhelpers).
type mainPanelState struct {
	ObjectKey string
}

type panelStates struct {
	Main *mainPanelState
}

type guiState struct {
	// the names of views in the current focus stack (last item is the current view)
	ViewStack  []string
	Panels     *panelStates
	ScreenMode WindowMaximisation

	// Filter tracks manual "/" filtering of the current side panel.
	Filter filterState
}

type filterState struct {
	// active is true while typing in the filter view or after committing it.
	active bool
	// panel is the side panel being filtered.
	panel panels.ISideListPanel
	// needle is the substring being filtered on.
	needle string
}

// WindowMaximisation determines how much space the selected window takes up.
type WindowMaximisation int

const (
	SCREEN_NORMAL WindowMaximisation = iota
	SCREEN_HALF
	SCREEN_FULL
)

// getScreenMode resolves the initial screen mode from cfg.User.Gui.ScreenMode
// ("normal"|"half"|"fullscreen"); an empty or unrecognized value falls back to normal.
func getScreenMode(cfg *config.Config) WindowMaximisation {
	switch cfg.User.Gui.ScreenMode {
	case "half":
		return SCREEN_HALF
	case "fullscreen":
		return SCREEN_FULL
	default:
		return SCREEN_NORMAL
	}
}

// NewGui builds a new gui handler. Run() (s2-gui-core-viewsb) starts the mainloop.
func NewGui(cfg *config.Config, client *aws.Client, errorChan chan error) (*Gui, error) {
	initialState := guiState{
		Panels: &panelStates{
			Main: &mainPanelState{ObjectKey: ""},
		},
		ViewStack:  []string{},
		ScreenMode: getScreenMode(cfg),
	}

	gui := &Gui{
		Log:           slog.Default(),
		State:         initialState,
		Config:        cfg,
		statusManager: &statusManager{},
		taskManager:   tasks.NewTaskManager(slog.Default()),
		ErrorChan:     errorChan,
		Client:        client,
	}
	gui.throttledRefresh = newThrottle(50*time.Millisecond, gui.refresh)
	gui.panelThrottles = make(map[string]*throttle)
	for name, reload := range gui.panelReloaders() {
		reload := reload
		gui.panelThrottles[name] = newThrottle(50*time.Millisecond, func() { go func() { _ = reload() }() })
	}

	return gui, nil
}

// panelReloaders pairs each side panel's view name with its AWS-backed reload func, shared by refresh() (all panels) and refreshFocusedPanel() (r key, one panel).
func (gui *Gui) panelReloaders() map[string]func() error {
	return map[string]func() error{
		"profile": gui.refreshProfile,
		"ecs":     gui.loadECSList,
		"ec2":     gui.loadEC2List,
		"s3":      gui.loadS3List,
		"eks":     gui.loadEKSList,
		"ecr":     gui.loadECRList,
		"secrets": gui.loadSecretsList,
	}
}

// refresh reloads every side panel from AWS concurrently (goroutine per panel, upstream gui.go:298 style); each load func gen-checks its own result before applying it, so a superseded profile switch mid-flight is dropped like any other async completion (contract §2.17). Called at startup, after a profile switch, and by the R/r manual-refresh keys, always through gui.throttledRefresh so bursts collapse into one reload.
func (gui *Gui) refresh() {
	for _, reload := range gui.panelReloaders() {
		reload := reload
		go func() { _ = reload() }()
	}
}

// ShouldRefresh reports whether the main panel needs re-rendering for this context key (i.e. the selected item/tab changed), recording the new key when it does.
func (gui *Gui) ShouldRefresh(key string) bool {
	if gui.State.Panels.Main.ObjectKey == key {
		return false
	}

	gui.State.Panels.Main.ObjectKey = key
	return true
}

// IgnoreStrings lists substrings that hide a list item.
// ponytail: always empty until s6-user-config adds UserConfig.Ignore.
func (gui *Gui) IgnoreStrings() []string {
	return nil
}

func (gui *Gui) Update(f func() error) {
	gui.g.Update(func(*gocui.Gui) error { return f() })
}

// goEvery runs function every interval on a background goroutine, skipping ticks while background threads are paused (subprocess active).
func (gui *Gui) goEvery(interval time.Duration, function func() error) {
	_ = function() // time.Tick doesn't run immediately, so fire once up front
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for range ticker.C {
			if !gui.PauseBackgroundThreads {
				_ = function()
			}
		}
	}()
}

// Run sets up the gocui backend (color scheme, error-panel drain, layout managers, views, keybindings), focuses the initial view, and blocks on the gocui main loop until quit.
func (gui *Gui) Run() error {
	defer gui.taskManager.Close()

	g, err := gocui.NewGui(gocui.NewGuiOpts{
		OutputMode:       gocui.OutputTrue,
		RuneReplacements: map[rune]string{},
	})
	if err != nil {
		return err
	}
	defer g.Close()

	g.Mouse = !gui.Config.User.Gui.IgnoreMouseEvents

	gui.g = g

	if err := gui.SetColorScheme(); err != nil {
		return err
	}

	go func() {
		for err := range gui.ErrorChan {
			if err == nil {
				continue
			}
			_ = gui.createErrorPanel(err.Error())
		}
	}()

	g.SetManager(gocui.ManagerFunc(gui.layout), gocui.ManagerFunc(gui.getFocusLayout()))

	if err := gui.createAllViews(); err != nil {
		return err
	}

	gui.setPanels()

	if err := gui.keybindings(g); err != nil {
		return err
	}

	if gui.g.CurrentView() == nil {
		view, err := gui.g.View(gui.initiallyFocusedViewName())
		if err != nil {
			return err
		}
		if err := gui.switchFocus(view); err != nil {
			return err
		}
	}

	// Initial population of every panel (contract §2.17: full refresh on startup).
	gui.throttledRefresh.Trigger()

	err = g.MainLoop()
	if err == gocui.ErrQuit {
		return nil
	}
	return err
}

// setPanels wires up gui.Panels from the panel constructors that exist today.
// Grows as later panels (EKS/ECR/Secrets at s5) land.
func (gui *Gui) setPanels() {
	gui.Panels = Panels{
		Profile: gui.getProfilePanel(),
		ECS:     gui.getECSPanel(),
		EC2:     gui.getEC2Panel(),
		S3:      gui.getS3Panel(),
		EKS:     gui.getEKSPanel(),
		ECR:     gui.getECRPanel(),
		Secrets: gui.getSecretsPanel(),
		Menu:    gui.getMenuPanel(),
	}
}
