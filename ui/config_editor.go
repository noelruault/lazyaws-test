// config_editor.go — the global "o" options-menu action (contract §2.18):
// opens the user config file in $EDITOR as a subprocess, upstream lazydocker's editFile/handleEditConfig style (pkg/gui/gui.go:429, pkg/gui/project_panel.go:213).
package ui

import (
	"os"
	"os/exec"

	"github.com/jesseduffield/gocui"

	"github.com/noelruault/lazyaws/config"
)

// handleOpenConfig opens the user config file in $VISUAL, falling back to
// $EDITOR, then "vi" if present on PATH.
func (gui *Gui) handleOpenConfig(g *gocui.Gui, v *gocui.View) error {
	editor := configEditor()
	if editor == "" {
		return gui.createErrorPanel("no editor defined in $VISUAL or $EDITOR")
	}

	return gui.WithWaitingStatus("opening editor", func() error {
		return gui.runSubprocess(exec.Command(editor, config.ConfigFilename()))
	})
}

func configEditor() string {
	if editor := os.Getenv("VISUAL"); editor != "" {
		return editor
	}
	if editor := os.Getenv("EDITOR"); editor != "" {
		return editor
	}
	if _, err := exec.LookPath("vi"); err == nil {
		return "vi"
	}
	return ""
}
