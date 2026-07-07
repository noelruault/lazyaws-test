package ui

import "github.com/charmbracelet/lipgloss"

func renderFooter(m model) string {
	profile := "default"
	if m.currentProfile != "" {
		profile = m.currentProfile
	}

	accountID := ""
	if m.client != nil {
		accountID = m.client.GetAccountID()
	}
	if accountID == "" {
		accountID = "no credentials (" + profile + ")"
	}
	statusKey := statusStyle.Render(accountID)

	// Prefer the live client region over the static config.
	region := ""
	if m.client != nil {
		region = m.client.GetRegion()
	}
	if region == "" {
		region = m.appCfg.Region
	}
	if region == "" {
		region = "auto"
	}

	w := layoutWidth
	if m.width > 0 {
		w = m.width
	}

	statusVal := statusText.
		Width(w - lipgloss.Width(statusKey)).
		Render("profile: " + profile + " | region: " + region)

	bar := lipgloss.JoinHorizontal(lipgloss.Top, statusKey, statusVal)
	return statusBarStyle.Width(w).Render(bar)
}
