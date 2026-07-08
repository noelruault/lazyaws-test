// theme.go — the lazyaws port of lazydocker's pkg/gui/theme.go + gocui.go color helpers
// (MIT, © 2018 Jesse Duffield).
package ui

import (
	"github.com/jesseduffield/gocui"
)

// gocuiColorMap maps config color keys to gocui attributes.
// ponytail: named colors only; upstream also parses hex via gookit/color — dropped until s6-user-config lets a user set a hex theme (add the IsValidHexValue branch then).
var gocuiColorMap = map[string]gocui.Attribute{
	"default":   gocui.ColorDefault,
	"black":     gocui.ColorBlack,
	"red":       gocui.ColorRed,
	"green":     gocui.ColorGreen,
	"yellow":    gocui.ColorYellow,
	"blue":      gocui.ColorBlue,
	"magenta":   gocui.ColorMagenta,
	"cyan":      gocui.ColorCyan,
	"white":     gocui.ColorWhite,
	"bold":      gocui.AttrBold,
	"reverse":   gocui.AttrReverse,
	"underline": gocui.AttrUnderline,
}

// GetGocuiAttribute gets the gocui color attribute from a key.
func GetGocuiAttribute(key string) gocui.Attribute {
	value, present := gocuiColorMap[key]
	if present {
		return value
	}
	return gocui.ColorDefault
}

// GetGocuiStyle bitwise-ORs the attributes obtained from the given keys.
func GetGocuiStyle(keys []string) gocui.Attribute {
	var attribute gocui.Attribute
	for _, key := range keys {
		attribute |= GetGocuiAttribute(key)
	}
	return attribute
}

// lazydocker's default theme (pkg/config/app_config.go). Hardcoded until s6-user-config reads these from Gui.Theme; then swap the literals for gui.Config.UserConfig.Gui.Theme.*.
var (
	themeActiveBorderColor   = []string{"green", "bold"}
	themeInactiveBorderColor = []string{"default"}
	themeOptionsTextColor    = []string{"blue"}
)

// GetOptionsPanelTextColor gets the color of the options panel text.
func (gui *Gui) GetOptionsPanelTextColor() gocui.Attribute {
	return GetGocuiStyle(themeOptionsTextColor)
}

// SetColorScheme sets the app-wide border colors.
func (gui *Gui) SetColorScheme() error {
	gui.g.FgColor = GetGocuiStyle(themeInactiveBorderColor)
	gui.g.SelFgColor = GetGocuiStyle(themeActiveBorderColor)
	gui.g.FrameColor = gui.g.FgColor
	gui.g.SelFrameColor = gui.g.SelFgColor
	return nil
}
