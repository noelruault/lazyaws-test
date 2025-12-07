package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

func renderTabsView(m model) string {
	var renderedTabs []string
	for i, t := range m.tabs {
		label := string(t)
		if i == m.activeIdx {
			renderedTabs = append(renderedTabs, activeTab.Render(label))
		} else {
			renderedTabs = append(renderedTabs, tab.Render(label))
		}
	}

	row := lipgloss.JoinHorizontal(lipgloss.Top, renderedTabs...)
	rowWidth := layoutWidth
	if m.width > 0 {
		rowWidth = m.width
	}
	gap := tabGap.Render(strings.Repeat(" ", max(0, rowWidth-lipgloss.Width(row)-2)))
	row = lipgloss.JoinHorizontal(lipgloss.Bottom, row, gap)
	return row
}

func (m model) renderServiceView(t appTab) string {
	contentWidth := layoutWidth
	if m.width > 0 {
		contentWidth = m.width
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
		lines = append(lines, listItem("client error: "+m.clientErr.Error()))
		return list.Render(lipgloss.JoinVertical(lipgloss.Left, lines...))
	}

	if m.loading[t] && !m.services[t].loaded {
		lines = append(lines, listItem("Loading…"))
		return list.Render(lipgloss.JoinVertical(lipgloss.Left, lines...))
	}

	if res, ok := m.services[t]; ok && res.loaded {
		if res.err != nil {
			lines = append(lines, listItem("error: "+res.err.Error()))
		} else if len(res.items) == 0 {
			lines = append(lines, listItem("No data found"))
		} else {
			for _, item := range res.items {
				lines = append(lines, listItem(item))
			}
		}
	} else {
		lines = append(lines, listItem("Select tab to load data"))
	}

	// Profile selector for Accounts tab
	if t == tabAccounts && len(m.profiles) > 0 {
		lines = append(lines, listItem("Profiles:"))
		for i, p := range m.profiles {
			prefix := "  "
			if i == m.selectedProfile {
				prefix = "→ "
			}
			lines = append(lines, listItem(prefix+p))
		}
	}

	instructions := base.MarginTop(1).Width(contentWidth).Render(m.helpText)
	body := lipgloss.JoinVertical(lipgloss.Left, lines...)
	return lipgloss.JoinVertical(
		lipgloss.Left,
		list.Width(contentWidth).Render(body),
		instructions,
	)
}
