// Package utils holds pure display helpers ported from lazydocker's pkg/utils
// (MIT, © 2018 Jesse Duffield), adapted for lazyaws.
//
// Table-rendering helpers back SideListPanel.RerenderList; NormalizeLinefeeds/FormatMap were added by s2-gui-focus-viewhelpersa. Only the pkg/utils members lazyaws actually uses are ported.
package utils

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/fatih/color"
	"github.com/mattn/go-runewidth"
)

// Loader returns the current frame of a spinner, advancing every 50ms off the wall clock.
func Loader() string {
	characters := "|/-\\"
	index := time.Now().UnixNano() / 50000000 % int64(len(characters))
	return characters[index : index+1]
}

// NormalizeLinefeeds removes all Windows and Mac style line feeds.
func NormalizeLinefeeds(str string) string {
	str = strings.Replace(str, "\r\n", "\n", -1)
	str = strings.Replace(str, "\r", "", -1)
	return str
}

// FormatMapItem formats a single key/value pair for display in a map.
func FormatMapItem(padding int, k string, v interface{}) string {
	return fmt.Sprintf("%s%s %v\n", strings.Repeat(" ", padding), ColoredString(k+":", color.FgYellow), fmt.Sprintf("%v", v))
}

// FormatMap formats a map for display, one padded key/value per line, keys sorted.
func FormatMap(padding int, m map[string]string) string {
	if len(m) == 0 {
		return "none\n"
	}

	output := "\n"

	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		output += FormatMapItem(padding, key, m[key])
	}

	return output
}

var decoloriseRe = regexp.MustCompile(`\x1B\[([0-9]{1,2}(;[0-9]{1,2})?)?[mK]`)

// ColoredString colours a string with a single fatih/color attribute.
// FgWhite is treated as "leave uncoloured" (light-terminal friendly), matching lazydocker's pkg/utils convention. The rest of pkg/utils is ported in stage 2.
func ColoredString(str string, colorAttribute color.Attribute) string {
	if colorAttribute == color.FgWhite {
		return str
	}
	return color.New(colorAttribute).SprintFunc()(str)
}

// OpensMenuStyle is used on menu items that open another menu.
func OpensMenuStyle(str string) string {
	return ColoredString(fmt.Sprintf("%s...", str), color.FgMagenta)
}

// Decolorise strips a string of ANSI colour escapes.
func Decolorise(str string) string {
	return decoloriseRe.ReplaceAllString(str, "")
}

// WithPadding pads a string (ignoring colour escapes when measuring width).
func WithPadding(str string, padding int) string {
	uncoloredStr := Decolorise(str)
	if padding < runewidth.StringWidth(uncoloredStr) {
		return str
	}
	return str + strings.Repeat(" ", padding-runewidth.StringWidth(uncoloredStr))
}

// RenderTable takes an array of string arrays and returns a padded table.
func RenderTable(rows [][]string) (string, error) {
	if len(rows) == 0 {
		return "", nil
	}
	if !displayArraysAligned(rows) {
		return "", errors.New("Each item must return the same number of strings to display")
	}

	columnPadWidths := getPadWidths(rows)
	paddedDisplayRows := getPaddedDisplayStrings(rows, columnPadWidths)

	return strings.Join(paddedDisplayRows, "\n"), nil
}

func getPadWidths(rows [][]string) []int {
	if len(rows[0]) <= 1 {
		return []int{}
	}
	columnPadWidths := make([]int, len(rows[0])-1)
	for i := range columnPadWidths {
		for _, cells := range rows {
			uncoloredCell := Decolorise(cells[i])

			if runewidth.StringWidth(uncoloredCell) > columnPadWidths[i] {
				columnPadWidths[i] = runewidth.StringWidth(uncoloredCell)
			}
		}
	}
	return columnPadWidths
}

func getPaddedDisplayStrings(rows [][]string, columnPadWidths []int) []string {
	paddedDisplayRows := make([]string, len(rows))
	for i, cells := range rows {
		for j, columnPadWidth := range columnPadWidths {
			paddedDisplayRows[i] += WithPadding(cells[j], columnPadWidth) + " "
		}
		paddedDisplayRows[i] += cells[len(columnPadWidths)]
	}
	return paddedDisplayRows
}

// displayArraysAligned returns true if every row has the same number of cells.
func displayArraysAligned(stringArrays [][]string) bool {
	for _, cells := range stringArrays {
		if len(cells) != len(stringArrays[0]) {
			return false
		}
	}
	return true
}
