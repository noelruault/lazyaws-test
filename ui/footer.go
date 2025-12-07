package ui

import "github.com/charmbracelet/lipgloss"

func renderFooter(m model) string {
	accountID := ""
	if m.client != nil {
		accountID = m.client.GetAccountID()
	}
	if accountID == "" {
		accountID = "STATUS"
	}
	statusKey := statusStyle.Render(accountID)
	encoding := encodingStyle.Render("UTF-8")

	profile := "default"
	if m.currentProfile != "" {
		profile = m.currentProfile
	}

	region := m.appCfg.Region
	if region == "" && m.client != nil {
		region = m.client.GetRegion()
	}
	if region == "" {
		region = "auto"
	}

	statusValText := "profile: " + profile + " | region: " + region
	profileCell := fishCakeStyle.Render("🍥 Fish Cake")

	w := layoutWidth
	if m.width > 0 {
		w = m.width
	}

	statusVal := statusText.
		Width(w - lipgloss.Width(statusKey) - lipgloss.Width(encoding) - lipgloss.Width(profileCell) - lipgloss.Width(" ")).
		Render(statusValText)

	bar := lipgloss.JoinHorizontal(lipgloss.Top,
		statusKey,
		statusVal,
		encoding,
		profileCell,
	)

	return statusBarStyle.Width(w).Render(bar)
}
