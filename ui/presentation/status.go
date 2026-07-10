// Package presentation holds pure display-string functions — the lazyaws port of lazydocker's pkg/gui/presentation (MIT, © 2018 Jesse Duffield).
//
// Convention: every function here is pure (no gocui, no AWS calls, no I/O). It takes a domain value plus display config and returns table cells / strings with fatih/color colouring, so panels stay thin and the display logic is unit-testable without a running Gui (contract §2.16, tested in §2.20).
//
// This file is the skeleton only: the shared status-indicator table that every panel reuses, plus the styling convention. Panel-specific GetXDisplayStrings functions land with each panel ticket (s3–s5), not here.
package presentation

import (
	"strings"

	"github.com/fatih/color"

	"github.com/noelruault/lazyaws/ui/utils"
)

// StatusStyle selects how a status cell renders. Mirrors lazydocker's gui.statusStyle (upstream ContainerStatusHealthStyle: icon|short|long).
type StatusStyle string

const (
	StatusStyleIcon  StatusStyle = "icon"  // ▶ ⨯ ⟳ − !
	StatusStyleShort StatusStyle = "short" // R X P S F
	StatusStyleLong  StatusStyle = "long"  // the raw AWS state word (default)
)

// statusKind is the normalized state shared across every AWS service, so one colour/icon table serves EC2 "running", ECS "ACTIVE", RDS "available", etc.
// Panels never pick colours themselves — they pass the raw state to StatusCell.
type statusKind int

const (
	statusUnknown statusKind = iota
	statusRunning
	statusStopped
	statusPending
	statusStopping
	statusFailed
)

// statusStyleTable is THE status table (contract §2.16). One row per kind; no per-panel duplication. "long" style shows the raw state, so no long column here.
var statusStyleTable = map[statusKind]struct {
	icon  string
	short string
	color color.Attribute
}{
	statusRunning:  {"▶", "R", color.FgGreen},
	statusStopped:  {"⨯", "X", color.FgRed},
	statusPending:  {"⟳", "P", color.FgYellow},
	statusStopping: {"−", "S", color.FgYellow},
	statusFailed:   {"!", "F", color.FgRed},
	statusUnknown:  {"?", "?", color.FgWhite},
}

// stateAliases maps raw (lower-cased) state strings AWS services return to a normalized kind. Keep synonyms here as panels surface new states — never scatter state→colour decisions across panel files.
var stateAliases = map[string]statusKind{
	"running":           statusRunning,
	"active":            statusRunning,
	"available":         statusRunning,
	"healthy":           statusRunning,
	"ok":                statusRunning, // CloudWatch alarm state
	"stopped":           statusStopped,
	"inactive":          statusStopped,
	"terminated":        statusStopped,
	"pending":           statusPending,
	"provisioning":      statusPending,
	"creating":          statusPending,
	"activating":        statusPending,
	"insufficient_data": statusPending, // CloudWatch alarm state
	"stopping":          statusStopping,
	"shutting-down":     statusStopping,
	"draining":          statusStopping,
	"deleting":          statusStopping,
	"deactivating":      statusStopping,
	"failed":            statusFailed,
	"unhealthy":         statusFailed,
	"error":             statusFailed,
	"alarm":             statusFailed, // CloudWatch alarm state
}

// StatusCell renders a coloured status indicator for a raw AWS state string in the requested style. icon/short use the shared glyph table; long shows the raw state verbatim (upstream convention). Unknown states fall back to "?".
func StatusCell(rawState string, style StatusStyle) string {
	kind := statusUnknown
	if k, ok := stateAliases[strings.ToLower(strings.TrimSpace(rawState))]; ok {
		kind = k
	}
	row := statusStyleTable[kind]

	var text string
	switch style {
	case StatusStyleIcon:
		text = row.icon
	case StatusStyleShort:
		text = row.short
	default: // long (and unrecognised styles)
		text = rawState
	}
	return utils.ColoredString(text, row.color)
}

// GetProfileDisplayStrings renders one profile-panel row. The currently-connected
// profile (currentProfile) shows region + account id and is bolded; every other
// profile shows its bare name. accountID empty (still connecting/no credentials)
// shows "no credentials" instead.
func GetProfileDisplayStrings(profile, currentProfile, region, accountID string) []string {
	if profile != currentProfile {
		return []string{profile}
	}

	display := profile + " ▸ no credentials"
	if accountID != "" {
		display = profile + " ▸ " + region + " ▸ " + accountID
	}

	return []string{utils.ColoredString(display, color.Bold)}
}
