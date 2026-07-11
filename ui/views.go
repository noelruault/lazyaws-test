// views.go — the lazyaws port of lazydocker's pkg/gui/views.go (MIT, © 2018 Jesse Duffield).
package ui

import (
	"github.com/jesseduffield/gocui"
)

// Views holds one gocui view per window in the layout.
type Views struct {
	// side panels
	Profile *gocui.View
	ECS     *gocui.View
	EC2     *gocui.View
	S3      *gocui.View
	EKS     *gocui.View
	ECR     *gocui.View
	Secrets *gocui.View

	// main panel
	Main *gocui.View

	// bottom line
	Options      *gocui.View
	Information  *gocui.View
	AppStatus    *gocui.View
	FilterPrefix *gocui.View // prompt shown next to the filter input
	Filter       *gocui.View // where you type the filter substring

	// popups
	Confirmation *gocui.View
	Menu         *gocui.View

	// covers everything when it appears (terminal too small)
	Limit *gocui.View
}

type viewNameMapping struct {
	viewPtr **gocui.View
	name    string
	// autoPosition true: arrangement.go (s2-gui-layout-arrangement) sizes/positions the view. Otherwise the view is positioned manually (popups).
	autoPosition bool
}

// autoPositionedViewNames lists the views that layout() (s2-gui-layout-arrangement) sizes/positions every frame, in the order they should be laid out.
func (gui *Gui) autoPositionedViewNames() []string {
	names := make([]string, 0, len(gui.orderedViewNameMappings()))
	for _, mapping := range gui.orderedViewNameMappings() {
		if mapping.autoPosition {
			names = append(names, mapping.name)
		}
	}
	return names
}

func (gui *Gui) orderedViewNameMappings() []viewNameMapping {
	return []viewNameMapping{
		// first layer — no overlapping views, so intra-layer order is irrelevant
		{viewPtr: &gui.Views.Profile, name: "profile", autoPosition: true},
		{viewPtr: &gui.Views.ECS, name: "ecs", autoPosition: true},
		{viewPtr: &gui.Views.EC2, name: "ec2", autoPosition: true},
		{viewPtr: &gui.Views.S3, name: "s3", autoPosition: true},
		{viewPtr: &gui.Views.EKS, name: "eks", autoPosition: true},
		{viewPtr: &gui.Views.ECR, name: "ecr", autoPosition: true},
		{viewPtr: &gui.Views.Secrets, name: "secrets", autoPosition: true},

		{viewPtr: &gui.Views.Main, name: "main", autoPosition: true},

		// bottom line
		{viewPtr: &gui.Views.Options, name: "options", autoPosition: true},
		{viewPtr: &gui.Views.AppStatus, name: "appStatus", autoPosition: true},
		{viewPtr: &gui.Views.Information, name: "information", autoPosition: true},
		{viewPtr: &gui.Views.Filter, name: "filter", autoPosition: true},
		{viewPtr: &gui.Views.FilterPrefix, name: "filterPrefix", autoPosition: true},

		// popups
		{viewPtr: &gui.Views.Menu, name: "menu", autoPosition: false},
		{viewPtr: &gui.Views.Confirmation, name: "confirmation", autoPosition: false},

		// covers everything else when it appears
		{viewPtr: &gui.Views.Limit, name: "limit", autoPosition: true},
	}
}

// createAllViews creates every view up front (gocui needs them to exist before they can be positioned or written to) and sets their static properties.
func (gui *Gui) createAllViews() error {
	frameRunes := []rune{'─', '│', '╭', '╮', '╰', '╯'} // rounded (default)
	switch gui.Config.User.Gui.Border {
	case "single":
		frameRunes = []rune{'─', '│', '┌', '┐', '└', '┘'}
	case "double":
		frameRunes = []rune{'═', '║', '╔', '╗', '╚', '╝'}
	case "hidden":
		frameRunes = []rune{' ', ' ', ' ', ' ', ' ', ' '}
	}

	selectedLineBgColor := GetGocuiStyle(gui.Config.User.Gui.Theme.SelectedLineBgColor)

	var err error
	for _, mapping := range gui.orderedViewNameMappings() {
		// SetView creates the view if absent, returning ErrUnknownView as a
		// (non-fatal) signal that it was newly created. Any other error is real.
		*mapping.viewPtr, err = gui.g.SetView(mapping.name, 0, 0, 10, 10, 0)
		if err != nil && err.Error() != gocui.ErrUnknownView.Error() {
			return err
		}
		(*mapping.viewPtr).FrameRunes = frameRunes
		(*mapping.viewPtr).FgColor = gocui.ColorDefault
	}

	gui.Views.Main.Wrap = gui.Config.User.Gui.WrapMainPanel
	// interactive containers add carriage returns; strip them so logs render cleanly
	gui.Views.Main.IgnoreCarriageReturns = true

	// side panels: highlighted list with a numbered title prefix [1]–[7]
	for i, sp := range []struct {
		view  *gocui.View
		title string
	}{
		{gui.Views.Profile, "Profiles"},
		{gui.Views.ECS, "ECS"},
		{gui.Views.EC2, "EC2"},
		{gui.Views.S3, "S3"},
		{gui.Views.EKS, "EKS"},
		{gui.Views.ECR, "ECR"},
		{gui.Views.Secrets, "Secrets"},
	} {
		sp.view.Title = sp.title
		sp.view.TitlePrefix = "[" + string(rune('1'+i)) + "]"
		sp.view.Highlight = true
		sp.view.SelBgColor = selectedLineBgColor
	}

	gui.Views.Options.Frame = false

	gui.Views.AppStatus.FgColor = gocui.ColorCyan
	gui.Views.AppStatus.Frame = false

	gui.Views.Information.Frame = false
	gui.Views.Information.FgColor = gocui.ColorGreen

	gui.Views.Confirmation.Visible = false
	gui.Views.Confirmation.Wrap = true

	gui.Views.Menu.Visible = false
	gui.Views.Menu.SelBgColor = selectedLineBgColor

	gui.Views.Limit.Visible = false
	gui.Views.Limit.Title = "Not enough space to render panels"
	gui.Views.Limit.Wrap = true

	gui.Views.FilterPrefix.BgColor = gocui.ColorDefault
	gui.Views.FilterPrefix.FgColor = gocui.ColorGreen
	gui.Views.FilterPrefix.Frame = false

	gui.Views.Filter.BgColor = gocui.ColorDefault
	gui.Views.Filter.FgColor = gocui.ColorGreen
	gui.Views.Filter.Editable = true
	gui.Views.Filter.Frame = false
	gui.Views.Filter.Editor = gocui.EditorFunc(gui.wrapEditor(gocui.SimpleEditor))

	_ = gui.setViewContent(gui.Views.FilterPrefix, gui.filterPrompt())

	return nil
}
