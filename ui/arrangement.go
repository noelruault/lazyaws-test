// arrangement.go — the lazyaws port of lazydocker's pkg/gui/arrangement.go (MIT, © 2018 Jesse Duffield).
//
// Uses the boxlayout package, along with app state, to arrange the side panels,
// main panel and bottom info line on screen.
package ui

import (
	"github.com/jesseduffield/lazycore/pkg/boxlayout"
	"github.com/mattn/go-runewidth"
	"github.com/samber/lo"

	"github.com/noelruault/lazyaws/ui/utils"
)

const infoSectionPadding = " "

// ponytail: hardcoded until s6-user-config adds UserConfig.Gui.{SidePanelWidth,ShowBottomLine,ExpandFocusedSidePanel}.
// sidePanelWidthRatio is a var (not const) so 1/sidePanelWidthRatio truncates at
// runtime like upstream's config-driven ratio, instead of failing as an inexact constant conversion.
var sidePanelWidthRatio = 0.333

const (
	showBottomLine         = true
	expandFocusedSidePanel = true
)

func (gui *Gui) getWindowDimensions(informationStr string, appStatus string) map[string]boxlayout.Dimensions {
	minimumHeight := 9
	minimumWidth := 10
	width, height := gui.g.Size()
	if width < minimumWidth || height < minimumHeight {
		return boxlayout.ArrangeWindows(&boxlayout.Box{Window: "limit"}, 0, 0, width, height)
	}

	sideSectionWeight, mainSectionWeight := gui.getMidSectionWeights()

	sidePanelsDirection := boxlayout.COLUMN
	portraitMode := width <= 84 && height > 45
	if portraitMode {
		sidePanelsDirection = boxlayout.ROW
	}

	showInfoSection := showBottomLine || gui.State.Filter.active
	infoSectionSize := 0
	if showInfoSection {
		infoSectionSize = 1
	}

	root := &boxlayout.Box{
		Direction: boxlayout.ROW,
		Children: []*boxlayout.Box{
			{
				Direction: sidePanelsDirection,
				Weight:    1,
				Children: []*boxlayout.Box{
					{
						Direction:           boxlayout.ROW,
						Weight:              sideSectionWeight,
						ConditionalChildren: gui.sidePanelChildren,
					},
					{
						Window: "main",
						Weight: mainSectionWeight,
					},
				},
			},
			{
				Direction: boxlayout.COLUMN,
				Size:      infoSectionSize,
				Children:  gui.infoSectionChildren(informationStr, appStatus),
			},
		},
	}

	return boxlayout.ArrangeWindows(root, 0, 0, width, height)
}

// getMidSectionWeights decides how the side column and main panel split the
// available width, honoring the current screen mode (SCREEN_HALF/SCREEN_FULL).
func (gui *Gui) getMidSectionWeights() (int, int) {
	currentWindow := gui.currentStaticViewName()

	// sidePanelWidthRatio is a ratio (e.g. .333 -> weight 1 against 2)
	mainSectionWeight := int(1/sidePanelWidthRatio) - 1
	sideSectionWeight := 1

	if currentWindow == "main" && gui.State.ScreenMode == SCREEN_FULL {
		mainSectionWeight = 1
		sideSectionWeight = 0
	} else {
		if gui.State.ScreenMode == SCREEN_HALF {
			mainSectionWeight = 1
		} else if gui.State.ScreenMode == SCREEN_FULL {
			mainSectionWeight = 0
		}
	}

	return sideSectionWeight, mainSectionWeight
}

func (gui *Gui) infoSectionChildren(informationStr string, appStatus string) []*boxlayout.Box {
	result := []*boxlayout.Box{}

	if len(appStatus) > 0 {
		result = append(result,
			&boxlayout.Box{
				Window: "appStatus",
				Size:   runewidth.StringWidth(appStatus) + runewidth.StringWidth(infoSectionPadding),
			},
		)
	}

	if gui.State.Filter.active {
		return append(result, []*boxlayout.Box{
			{
				Window: "filterPrefix",
				Size:   runewidth.StringWidth(gui.filterPrompt()),
			},
			{
				Window: "filter",
				Weight: 1,
			},
		}...)
	}

	result = append(result,
		[]*boxlayout.Box{
			{
				Window: "options",
				Weight: 1,
			},
			{
				Window: "information",
				// informationStr may carry colour codes, so decolorise before measuring it
				Size: runewidth.StringWidth(infoSectionPadding) + runewidth.StringWidth(utils.Decolorise(informationStr)),
			},
		}...,
	)

	return result
}

// sidePanelChildren is a boxlayout.ConditionalChildren callback: it reads the
// live side-panel names + focus state off gui and delegates the pure box-tree
// arithmetic to sidePanelBoxes (kept separate so it's testable without a *Gui).
func (gui *Gui) sidePanelChildren(width int, height int) []*boxlayout.Box {
	return sidePanelBoxes(gui.sideViewNames(), gui.currentSideViewName(), gui.State.ScreenMode, height)
}

// sidePanelBoxes decides the size/weight of each side panel box for the given
// terminal height and screen mode:
//   - SCREEN_FULL/SCREEN_HALF: only the focused panel is visible (full height)
//   - height >= 28: normal mode, optionally with an accordion (focused panel weight 2)
//   - height < 28: squashed mode, unfocused panels shrink to 1-3 rows
//
// The profile panel behaves like upstream's project panel: fixed Size 3 when
// unfocused, expanding to Weight 2 when focused, in normal (non-squashed) mode.
func sidePanelBoxes(sideWindowNames []string, currentWindow string, screenMode WindowMaximisation, height int) []*boxlayout.Box {
	if screenMode == SCREEN_FULL || screenMode == SCREEN_HALF {
		fullHeightBox := func(window string) *boxlayout.Box {
			if window == currentWindow {
				return &boxlayout.Box{Window: window, Weight: 1}
			}
			return &boxlayout.Box{Window: window, Size: 0}
		}

		return lo.Map(sideWindowNames, func(window string, _ int) *boxlayout.Box {
			return fullHeightBox(window)
		})
	} else if height >= 28 {
		accordionBox := func(defaultBox *boxlayout.Box) *boxlayout.Box {
			if expandFocusedSidePanel && defaultBox.Window == currentWindow {
				return &boxlayout.Box{Window: defaultBox.Window, Weight: 2}
			}
			return defaultBox
		}

		if len(sideWindowNames) > 0 && sideWindowNames[0] == "profile" {
			profileBox := &boxlayout.Box{Window: sideWindowNames[0], Size: 3}
			if currentWindow == sideWindowNames[0] {
				profileBox = &boxlayout.Box{Window: sideWindowNames[0], Weight: 2}
			}

			return append([]*boxlayout.Box{profileBox}, lo.Map(sideWindowNames[1:], func(window string, _ int) *boxlayout.Box {
				return accordionBox(&boxlayout.Box{Window: window, Weight: 1})
			})...)
		}

		return lo.Map(sideWindowNames, func(window string, _ int) *boxlayout.Box {
			return accordionBox(&boxlayout.Box{Window: window, Weight: 1})
		})
	} else {
		squashedHeight := 1
		if height >= 21 {
			squashedHeight = 3
		}

		squashedSidePanelBox := func(window string) *boxlayout.Box {
			if window == currentWindow {
				return &boxlayout.Box{Window: window, Weight: 1}
			}
			return &boxlayout.Box{Window: window, Size: squashedHeight}
		}

		return lo.Map(sideWindowNames, func(window string, _ int) *boxlayout.Box {
			return squashedSidePanelBox(window)
		})
	}
}
