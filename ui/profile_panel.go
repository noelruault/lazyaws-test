// profile_panel.go — the lazyaws port of lazydocker's pkg/gui/project_panel.go
// (MIT, © 2018 Jesse Duffield), adapted: lazyaws has no docker-compose project concept, so this panel drives AWS profile selection instead (contract §2.9).
package ui

import (
	"bufio"
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/jesseduffield/gocui"

	"github.com/noelruault/lazyaws/apps/aws"
	"github.com/noelruault/lazyaws/ui/panels"
	"github.com/noelruault/lazyaws/ui/presentation"
	"github.com/noelruault/lazyaws/ui/tasks"
)

func (gui *Gui) getProfilePanel() *panels.SideListPanel[string] {
	return &panels.SideListPanel[string]{
		ContextState: &panels.ContextState[string]{
			GetMainTabs: func() []panels.MainTab[string] {
				return []panels.MainTab[string]{
					{Key: "credentials", Title: "Credentials", Render: gui.renderProfileCredentials},
					{Key: "config", Title: "Config", Render: gui.renderProfileConfig},
				}
			},
			GetItemContextCacheKey: func(profile string) string {
				return "profile-" + profile
			},
		},

		ListPanel: panels.ListPanel[string]{
			List: panels.NewFilteredList[string](),
			View: gui.Views.Profile,
		},
		NoItemsMessage: "no AWS profiles found in ~/.aws/config",
		Gui:            gui.intoInterface(),

		Sort: func(a, b string) bool { return a < b },
		GetTableCells: func(profile string) []string {
			region, accountID := "", ""
			if profile == gui.CurrentProfile && gui.Client != nil {
				region = gui.Client.GetRegion()
				accountID = gui.Client.GetAccountID()
			}
			return presentation.GetProfileDisplayStrings(profile, gui.CurrentProfile, region, accountID)
		},
	}
}

// refreshProfile (re)loads the profile list from ~/.aws/config, preserving the currently-connected profile's selection. Called once at startup by Gui.Run()
// (s2-gui-core-viewsb) and after every successful profile switch;
// s6-refresh-strategy wires R/r to it later.
func (gui *Gui) refreshProfile() error {
	gui.Panels.Profile.SetItems(listAWSProfiles())

	if gui.CurrentProfile != "" {
		for i, p := range gui.Panels.Profile.List.GetItems() {
			if p == gui.CurrentProfile {
				gui.Panels.Profile.SetSelectedLineIdx(i)
				break
			}
		}
	}

	return gui.Panels.Profile.RerenderList()
}

// handleProfileSwitch is the "profile" view's enter override (registered in keybindings.go ahead of the generic side-panel enter loop): committing on a profile switches to it instead of focusing the main panel.
func (gui *Gui) handleProfileSwitch(g *gocui.Gui, v *gocui.View) error {
	profile, err := gui.Panels.Profile.GetSelectedItem()
	if err != nil {
		return nil
	}
	return gui.switchProfile(profile)
}

// switchProfile is the profile-switch flow (contract §2.9): bump gui.Gen so in-flight results from the superseded client are dropped on arrival, connect off the UI thread via WithWaitingStatus, then on success swap the client and reset dependent panel state. On failure the old client/state are left as-is.
func (gui *Gui) switchProfile(profile string) error {
	gui.Gen++
	gen := gui.Gen

	return gui.WithWaitingStatus("switching profile", func() error {
		timeoutCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		client, err := aws.NewClientWithProfile(timeoutCtx, profile, "")
		if err != nil {
			return err
		}

		return gui.applyProfileSwitch(gen, profile, client)
	})
}

// applyProfileSwitch commits a completed profile connection unless a later switch has already superseded it (gen != gui.Gen) — the load-bearing stale-generation-drop guard: every async completion checks msg.gen == gui.Gen before applying its result, so a slow connection landing after a newer switch never clobbers the newer profile's state.
func (gui *Gui) applyProfileSwitch(gen int, profile string, client *aws.Client) error {
	if gen != gui.Gen {
		return nil
	}

	gui.Client = client
	gui.CurrentProfile = profile
	gui.resetDependentPanelState()

	gui.throttledRefresh.Trigger()
	return nil
}

// resetDependentPanelState clears every OTHER side panel's items on a profile switch (contract §2.9: "reset ALL panel state"). The profile panel itself is untouched — refreshProfile() re-renders it to reflect the new current profile.
// ponytail: EKS/ECR are nil until their tickets (s5) construct them, so those checks are no-ops today.
func (gui *Gui) resetDependentPanelState() {
	gui.State.Panels.Main.ObjectKey = ""

	gui.ecsDrill = ecsDrillState{}
	gui.Views.ECS.Title = "ECS"
	gui.Panels.ECS.SetItems(nil)

	if gui.Panels.EC2 != nil {
		gui.Panels.EC2.SetItems(nil)
	}
	if gui.Panels.S3 != nil {
		gui.Panels.S3.SetItems(nil)
	}
	gui.s3Objects = s3ObjectsState{}
	if gui.Panels.EKS != nil {
		gui.Panels.EKS.SetItems(nil)
	}
	if gui.Panels.ECR != nil {
		gui.Panels.ECR.SetItems(nil)
	}
	if gui.Panels.Secrets != nil {
		gui.Panels.Secrets.SetItems(nil)
	}
	gui.secretsReveal = secretsRevealState{}
	gui.secretsShowDeleted = false
}

func (gui *Gui) renderProfileCredentials(profile string) tasks.TaskFunc {
	return gui.NewSimpleRenderStringTask(func() string {
		if profile != gui.CurrentProfile || gui.Client == nil {
			return "not connected — press enter to switch to this profile"
		}

		lines := []string{
			"Account ID: " + orNone(gui.Client.GetAccountID()),
			"Region: " + orNone(gui.Client.GetRegion()),
		}
		// ponytail: cache state + expiry live in ~/.lazyaws/session, but apps/aws doesn't export a reader for it yet (session.go's cachedSession/ loadCachedSession are private) — deferred to a backend ticket rather than reaching into apps/aws from here (spec.md: apps/aws stays as-is).
		return strings.Join(lines, "\n")
	})
}

func (gui *Gui) renderProfileConfig(profile string) tasks.TaskFunc {
	return gui.NewSimpleRenderStringTask(func() string {
		return readAWSConfigSection(profile)
	})
}

func orNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}

// readAWSConfigSection returns the raw ~/.aws/config section for profile, header included ("[default]" or "[profile <name>]" per the AWS CLI format).
func readAWSConfigSection(profile string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "no ~/.aws/config found"
	}

	data, err := os.ReadFile(filepath.Join(home, ".aws", "config"))
	if err != nil {
		return "no ~/.aws/config found"
	}

	header := "[profile " + profile + "]"
	if profile == "default" {
		header = "[default]"
	}

	var section []string
	inSection := false
	for _, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			inSection = trimmed == header
			if inSection {
				section = append(section, line)
			}
			continue
		}
		if inSection && trimmed != "" {
			section = append(section, line)
		}
	}

	if len(section) == 0 {
		return "no config section found for profile " + profile
	}
	return strings.Join(section, "\n")
}

// listAWSProfiles returns the sorted, deduplicated profile names found as section headers in ~/.aws/config (both "[name]" and "[profile name]" forms).
func listAWSProfiles() []string {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	f, err := os.Open(filepath.Join(home, ".aws", "config"))
	if err != nil {
		return nil
	}
	defer f.Close()

	seen := map[string]bool{}
	var profiles []string

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "[") || !strings.HasSuffix(line, "]") {
			continue
		}
		line = strings.TrimPrefix(line, "[")
		line = strings.TrimSuffix(line, "]")
		line = strings.TrimSpace(strings.TrimPrefix(line, "profile "))
		if line == "" || seen[line] {
			continue
		}
		seen[line] = true
		profiles = append(profiles, line)
	}
	if err := scanner.Err(); err != nil {
		return profiles
	}
	sort.Strings(profiles)
	return profiles
}
