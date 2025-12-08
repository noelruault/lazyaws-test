package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// TabBar is a tiny reusable tab renderer (labels + active index).
type TabBar struct {
	Labels []string
	Active int
}

func (t TabBar) Render(width int) string {
	var rendered []string
	for i, label := range t.Labels {
		if i == t.Active {
			rendered = append(rendered, activeTab.Render(label))
		} else {
			rendered = append(rendered, tab.Render(label))
		}
	}
	row := lipgloss.JoinHorizontal(lipgloss.Top, rendered...)
	if width <= 0 {
		width = layoutWidth
	}
	gap := tabGap.Render(strings.Repeat(" ", max(0, width-lipgloss.Width(row)-2)))
	return lipgloss.JoinHorizontal(lipgloss.Bottom, row, gap)
}
