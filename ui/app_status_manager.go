// Ported from lazydocker's pkg/gui/app_status_manager.go (MIT, © 2018 Jesse Duffield), adapted for lazyaws.
// Holds the bottom-line status spinner (WithWaitingStatus) plus the information/global-options content.
// The focus-change dispatch (renderPanelOptions) is deferred to s2-bottom-line-statusb — it calls the menu/confirmation renderers owned by s2-popups (call-graph SCC, see backlog "Proposed").
package ui

import (
	"time"

	"github.com/noelruault/lazyaws/ui/utils"
)

type appStatus struct {
	name       string
	statusType string
	duration   int
}

type statusManager struct {
	statuses []appStatus
}

func (m *statusManager) removeStatus(name string) {
	newStatuses := []appStatus{}
	for _, status := range m.statuses {
		if status.name != name {
			newStatuses = append(newStatuses, status)
		}
	}
	m.statuses = newStatuses
}

func (m *statusManager) addWaitingStatus(name string) {
	m.removeStatus(name)
	newStatus := appStatus{
		name:       name,
		statusType: "waiting",
		duration:   0,
	}
	m.statuses = append([]appStatus{newStatus}, m.statuses...)
}

func (m *statusManager) getStatusString() string {
	if len(m.statuses) == 0 {
		return ""
	}
	topStatus := m.statuses[0]
	if topStatus.statusType == "waiting" {
		return topStatus.name + " " + utils.Loader()
	}
	return topStatus.name
}

// WithWaitingStatus wraps a function and shows a waiting status while the function is still executing.
func (gui *Gui) WithWaitingStatus(name string, f func() error) error {
	go func() {
		gui.statusManager.addWaitingStatus(name)

		defer func() {
			gui.statusManager.removeStatus(name)
		}()

		go func() {
			ticker := time.NewTicker(time.Millisecond * 50)
			defer ticker.Stop()
			for range ticker.C {
				appStatus := gui.statusManager.getStatusString()
				if appStatus == "" {
					return
				}
				if err := gui.renderString(gui.g, "appStatus", appStatus); err != nil {
					gui.Log.Warn(err.Error())
				}
			}
		}()

		// ponytail: route errors through the existing ErrorChan (drained into createErrorPanel by
		// Run(), s2-gui-core-viewsb) instead of calling createErrorPanel inline as upstream does — keeps the status half decoupled from s2-popups. Same end result: an error panel.
		if err := f(); err != nil {
			gui.ErrorChan <- err
		}
	}()

	return nil
}

// getInformationContent is the right-hand side of the bottom line (the app version).
func (gui *Gui) getInformationContent() string {
	return gui.Version
}

// renderGlobalOptions renders the default key hints shown when no popup owns the options bar.
// Called by renderPanelOptions (s2-bottom-line-statusb) on every focus change.
func (gui *Gui) renderGlobalOptions() error {
	return gui.renderOptionsMap(map[string]string{
		"PgUp/PgDn": "Scroll",
		"← → ↑ ↓":   "Navigate",
		"q":         "Quit",
		"x":         "Menu",
	})
}
