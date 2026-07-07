package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// listRow is one selectable list entry: ID is the stable resource identifier
// (bucket/instance/repo/cluster/secret name) used to dispatch detail views,
// Label is the rendered text.
type listRow struct {
	ID    string
	Label string
}

// renderListWindow renders up to height rows windowed around the cursor, marking the cursor row. Pass cursor < 0 to render without a cursor mark.
// When the list overflows the window it appends a "showing a-b of N" line.
func renderListWindow(rows []listRow, cursor, height int) []string {
	n := len(rows)
	if n == 0 {
		return nil
	}
	if height <= 0 {
		height = 8
	}
	window := height
	if window > n {
		window = n
	}
	focus := cursor
	if focus < 0 {
		focus = 0
	}
	if focus >= n {
		focus = n - 1
	}
	start := focus - window/2
	if start+window > n {
		start = n - window
	}
	if start < 0 {
		start = 0
	}
	lines := make([]string, 0, window+1)
	for i := start; i < start+window; i++ {
		prefix := "  "
		if i == cursor {
			prefix = "→ "
		}
		lines = append(lines, listItem(prefix+rows[i].Label))
	}
	if n > window {
		lines = append(lines, listItem(fmt.Sprintf("showing %d-%d of %d", start+1, start+window, n)))
	}
	return lines
}

// renderErrorLine renders an error with the retry hint.
func renderErrorLine(err error) string {
	return errStyle.Render("error: " + err.Error() + " (r to retry)")
}

// listHeight derives the usable list height from the window height minus
// surrounding chrome. The tab-bar height is measured (it is the one piece that
// varies with width); the constant 11 covers the docStyle padding, the blank
// line after the tabs, the list header + rule, the help block, the footer
// block, and the "showing a-b of N" overflow line renderListWindow appends,
// so a fully-overflowing list frame lands exactly on the terminal height.
func (m model) listHeight() int {
	if m.height == 0 {
		return 8
	}
	chrome := 11 + lipgloss.Height(renderTabsView(m))
	h := m.height - chrome
	if h < 3 {
		h = 3
	}
	return h
}

func renderTabsView(m model) string {
	labels := make([]string, len(m.tabs))
	for i, t := range m.tabs {
		labels[i] = string(t)
	}
	width := layoutWidth
	if m.width > 0 {
		width = m.width
	}
	return TabBar{Labels: labels, Active: m.activeIdx}.Render(width)
}

// renderDetailPane renders the open detail view for a flat tab; the sensitive raw value stays masked until detailReveal.
func (m model) renderDetailPane(t appTab, width int) string {
	lines := []string{listHeader(string(t) + ": " + m.detailID)}
	switch {
	case m.detailLoading:
		lines = append(lines, listItem("Loading…"))
	case m.detailErr != nil:
		lines = append(lines, renderErrorLine(m.detailErr))
	default:
		for _, l := range m.detailLines {
			lines = append(lines, listItem(l))
		}
		// The value is fetched lazily on the first v press; metadata renders regardless.
		switch {
		case m.detailValueErr != nil:
			lines = append(lines, errStyle.Render("value unavailable: "+m.detailValueErr.Error()))
		case m.detailValueLoading:
			lines = append(lines, listItem("Value: loading…"))
		case !m.detailValueLoaded:
			lines = append(lines, listItem("Value: (press v to reveal)"))
		case !m.detailReveal:
			lines = append(lines, listItem("Value: (hidden, press v to reveal)"))
		case m.detailRaw == "":
			lines = append(lines, listItem("Value: (empty)"))
		default:
			lines = append(lines, listItem("Value:"))
			for _, l := range strings.Split(m.detailRaw, "\n") {
				lines = append(lines, listItem("  "+l))
			}
		}
	}
	return lipgloss.JoinVertical(
		lipgloss.Left,
		list.Width(width).Render(lipgloss.JoinVertical(lipgloss.Left, lines...)),
		base.MarginTop(1).Width(width).Render(m.helpFor(t)),
	)
}

func (m model) renderServiceView(t appTab) string {
	contentWidth := layoutWidth
	if m.width > 0 {
		contentWidth = m.width
	}

	if m.detailTab == t {
		return m.renderDetailPane(t, contentWidth)
	}

	label := string(t)
	for _, svc := range serviceTabs {
		if svc.tab == t {
			label = svc.label
			break
		}
	}

	lines := []string{listHeader(label)}

	if m.clientErr != nil {
		lines = append(lines, renderErrorLine(m.clientErr))
		return list.Render(lipgloss.JoinVertical(lipgloss.Left, lines...))
	}

	if m.loading[t] && !m.services[t].loaded {
		lines = append(lines, listItem("Loading…"))
		return list.Render(lipgloss.JoinVertical(lipgloss.Left, lines...))
	}

	if res, ok := m.services[t]; ok && res.loaded {
		switch {
		case res.err != nil:
			lines = append(lines, renderErrorLine(res.err))
		case len(res.items) == 0:
			lines = append(lines, listItem("No data found"))
		case t == tabAccounts:
			// Identity lines are informational; the profile list below carries the cursor.
			for _, row := range res.items {
				lines = append(lines, listItem(row.Label))
			}
		default:
			lines = append(lines, renderListWindow(res.items, m.cursors[t], m.listHeight())...)
		}
	} else {
		lines = append(lines, listItem("Select tab to load data"))
	}

	// Profile selector for Accounts tab, windowed to the budget left after the identity lines so the selection stays visible.
	if t == tabAccounts && len(m.profiles) > 0 {
		lines = append(lines, listItem("Profiles:"))
		h := m.listHeight() - len(lines)
		if h < 3 {
			h = 3
		}
		rows := make([]listRow, len(m.profiles))
		for i, p := range m.profiles {
			rows[i] = listRow{ID: p, Label: p}
		}
		lines = append(lines, renderListWindow(rows, m.selectedProfile, h)...)
	}

	instructions := base.MarginTop(1).Width(contentWidth).Render(m.helpFor(t))
	body := lipgloss.JoinVertical(lipgloss.Left, lines...)
	return lipgloss.JoinVertical(
		lipgloss.Left,
		list.Width(contentWidth).Render(body),
		instructions,
	)
}
