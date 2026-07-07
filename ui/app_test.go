package ui

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	awsapp "github.com/noelruault/lazyaws/apps/aws"
)

// testModel builds a model without touching AWS config or the network.
func testModel() model {
	return model{
		tabs:        []appTab{tabAccounts, tabECS, tabS3, tabSecrets},
		services:    make(map[appTab]serviceResult),
		loading:     make(map[appTab]bool),
		cursors:     make(map[appTab]int),
		ecsServices: map[string][]awsapp.ECSService{},
		ecsTasks:    map[string]map[string][]awsapp.ECSTask{},
		ecsDetails:  map[string]*awsapp.ECSClusterData{},
		ecsSelected: []int{0, 0, 0},
	}
}

func keyRunes(r rune) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}} }

func TestECSEnterAdvancesLevelWithCachedServices(t *testing.T) {
	m := testModel()
	m.activeIdx = 1 // tabECS
	m.ecsClusters = []awsapp.ECSCluster{{Name: "c1"}}
	m.ecsServices["c1"] = []awsapp.ECSService{{Name: "s1"}}

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	got := updated.(model)
	if got.ecsLevel != 1 {
		t.Fatalf("ecsLevel = %d, want 1", got.ecsLevel)
	}
	if !got.ecsLoading {
		t.Fatal("expected ecsLoading true after issuing the details load")
	}
}

func TestLoadECSClustersCmdWithoutClient(t *testing.T) {
	tests := []struct {
		name      string
		clientErr error
	}{
		{name: "client error set", clientErr: errors.New("bad creds")},
		{name: "nil client without error"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := testModel()
			m.clientErr = tt.clientErr

			cmd := m.loadECSClustersCmd()
			if !m.ecsLoading {
				t.Fatal("expected ecsLoading true after building the cmd")
			}
			msg := cmd() // must not panic on nil client
			loaded, ok := msg.(ecsClustersLoadedMsg)
			if !ok {
				t.Fatalf("msg = %T, want ecsClustersLoadedMsg", msg)
			}
			if loaded.err == nil {
				t.Fatal("expected error, got nil")
			}
			if tt.clientErr != nil && !errors.Is(loaded.err, tt.clientErr) {
				t.Fatalf("err = %v, want %v", loaded.err, tt.clientErr)
			}
		})
	}
}

func TestProfileSwitchResetsState(t *testing.T) {
	m := testModel()
	m.ecsClusters = []awsapp.ECSCluster{{Name: "c1"}}
	m.ecsServices["c1"] = []awsapp.ECSService{{Name: "s1"}}
	m.ecsTasks["c1"] = map[string][]awsapp.ECSTask{"s1": {}}
	m.ecsDetails["c1"] = &awsapp.ECSClusterData{}
	m.ecsLevel = 2
	m.ecsSelected = []int{1, 1, 1}
	m.ecsLoading = true
	m.ecsErr = errors.New("old error")
	m.ecsDetailTab = 2
	m.services[tabS3] = serviceResult{tab: tabS3, loaded: true}
	m.loading[tabS3] = true
	m.cursors[tabS3] = 4
	m.detailTab = tabSecrets
	m.detailID = "sec1"
	m.detailLines = []string{"ARN: x"}
	m.detailRaw = "hunter2"
	m.detailReveal = true
	m.ecsShowLogs = true
	m.ecsLogs = []awsapp.ECSLogStream{{Container: "app"}}
	m.ecsLogsScroll = 3
	m.ecsLogsTaskArn = "arn:aws:ecs:task/t1"

	updated, _ := m.Update(profileSwitchedMsg{profile: "other"})
	got := updated.(model)

	if got.currentProfile != "other" {
		t.Errorf("currentProfile = %q, want %q", got.currentProfile, "other")
	}
	if got.loadGen != m.loadGen+1 {
		t.Errorf("loadGen = %d, want %d", got.loadGen, m.loadGen+1)
	}
	if got.ecsLogsTaskArn != "" {
		t.Error("ecsLogsTaskArn not reset")
	}
	if got.ecsClusters != nil {
		t.Error("ecsClusters not reset")
	}
	if len(got.ecsServices) != 0 {
		t.Error("ecsServices not reset")
	}
	if len(got.ecsTasks) != 0 {
		t.Error("ecsTasks not reset")
	}
	if len(got.ecsDetails) != 0 {
		t.Error("ecsDetails not reset")
	}
	if got.ecsLevel != 0 {
		t.Errorf("ecsLevel = %d, want 0", got.ecsLevel)
	}
	if got.ecsErr != nil {
		t.Errorf("ecsErr = %v, want nil", got.ecsErr)
	}
	if got.ecsLoading {
		t.Error("ecsLoading not reset")
	}
	if got.ecsDetailTab != 0 {
		t.Errorf("ecsDetailTab = %d, want 0", got.ecsDetailTab)
	}
	for i, v := range got.ecsSelected {
		if v != 0 {
			t.Errorf("ecsSelected[%d] = %d, want 0", i, v)
		}
	}
	if _, ok := got.services[tabS3]; ok {
		t.Error("services cache not reset")
	}
	if got.loading[tabS3] {
		t.Error("loading state not reset")
	}
	if _, ok := got.cursors[tabS3]; ok {
		t.Error("cursors not reset")
	}
	if got.detailTab != "" || got.detailID != "" || got.detailLines != nil || got.detailRaw != "" || got.detailReveal {
		t.Error("detail pane state not reset")
	}
	if got.ecsShowLogs || got.ecsLogs != nil || got.ecsLogsScroll != 0 {
		t.Error("ECS logs state not reset")
	}
}

func TestKeyRouting(t *testing.T) {
	tests := []struct {
		name  string
		setup func() model
		key   tea.KeyMsg
		check func(t *testing.T, got model, cmd tea.Cmd)
	}{
		{
			name:  "q quits",
			setup: testModel,
			key:   keyRunes('q'),
			check: func(t *testing.T, got model, cmd tea.Cmd) {
				if cmd == nil {
					t.Fatal("expected quit cmd")
				}
				if _, ok := cmd().(tea.QuitMsg); !ok {
					t.Fatal("expected tea.QuitMsg")
				}
			},
		},
		{
			name:  "ctrl+c quits",
			setup: testModel,
			key:   tea.KeyMsg{Type: tea.KeyCtrlC},
			check: func(t *testing.T, got model, cmd tea.Cmd) {
				if cmd == nil {
					t.Fatal("expected quit cmd")
				}
				if _, ok := cmd().(tea.QuitMsg); !ok {
					t.Fatal("expected tea.QuitMsg")
				}
			},
		},
		{
			name: "r drops cache and re-issues load",
			setup: func() model {
				m := testModel()
				m.activeIdx = 2 // tabS3
				m.services[tabS3] = serviceResult{tab: tabS3, loaded: true, items: []listRow{{ID: "b", Label: "b"}}}
				return m
			},
			key: keyRunes('r'),
			check: func(t *testing.T, got model, cmd tea.Cmd) {
				if cmd == nil {
					t.Fatal("expected reload cmd")
				}
				if _, ok := got.services[tabS3]; ok {
					t.Fatal("expected cached S3 data dropped")
				}
			},
		},
		{
			name: "esc pops one ECS level",
			setup: func() model {
				m := testModel()
				m.activeIdx = 1 // tabECS
				m.ecsLevel = 1
				return m
			},
			key: tea.KeyMsg{Type: tea.KeyEsc},
			check: func(t *testing.T, got model, cmd tea.Cmd) {
				if got.ecsLevel != 0 {
					t.Fatalf("ecsLevel = %d, want 0", got.ecsLevel)
				}
				if cmd != nil {
					t.Fatal("expected no cmd")
				}
			},
		},
		{
			name: "backspace pops one ECS level",
			setup: func() model {
				m := testModel()
				m.activeIdx = 1 // tabECS
				m.ecsLevel = 2
				return m
			},
			key: tea.KeyMsg{Type: tea.KeyBackspace},
			check: func(t *testing.T, got model, cmd tea.Cmd) {
				if got.ecsLevel != 1 {
					t.Fatalf("ecsLevel = %d, want 1", got.ecsLevel)
				}
			},
		},
		{
			name: "esc at top level never quits",
			setup: func() model {
				m := testModel()
				m.activeIdx = 2 // tabS3
				return m
			},
			key: tea.KeyMsg{Type: tea.KeyEsc},
			check: func(t *testing.T, got model, cmd tea.Cmd) {
				if cmd != nil {
					t.Fatal("expected no cmd (esc must never quit)")
				}
			},
		},
		{
			name: "j moves flat-tab cursor",
			setup: func() model {
				m := testModel()
				m.activeIdx = 2 // tabS3
				m.services[tabS3] = serviceResult{tab: tabS3, loaded: true, items: []listRow{{ID: "a", Label: "a"}, {ID: "b", Label: "b"}}}
				return m
			},
			key: keyRunes('j'),
			check: func(t *testing.T, got model, cmd tea.Cmd) {
				if got.cursors[tabS3] != 1 {
					t.Fatalf("cursor = %d, want 1", got.cursors[tabS3])
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			updated, cmd := tt.setup().Update(tt.key)
			tt.check(t, updated.(model), cmd)
		})
	}
}

func TestSecretsEnterOpensDetail(t *testing.T) {
	m := testModel()
	m.activeIdx = 3 // tabSecrets
	m.services[tabSecrets] = serviceResult{tab: tabSecrets, loaded: true, items: []listRow{{ID: "sec1", Label: "sec1"}}}

	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	got := updated.(model)
	if got.detailTab != tabSecrets || got.detailID != "sec1" {
		t.Fatalf("detailTab/detailID = %q/%q, want Secrets/sec1", got.detailTab, got.detailID)
	}
	if !got.detailLoading {
		t.Fatal("expected detailLoading true after issuing the detail load")
	}
	if cmd == nil {
		t.Fatal("expected detail load cmd")
	}
	msg := cmd() // nil client must yield an error message, not a panic
	dm, ok := msg.(resourceDetailMsg)
	if !ok {
		t.Fatalf("msg = %T, want resourceDetailMsg", msg)
	}
	if dm.err == nil {
		t.Fatal("expected error from nil client, got nil")
	}
}

func TestResourceDetailMsg(t *testing.T) {
	openDetail := func() model {
		m := testModel()
		m.detailTab = tabSecrets
		m.detailID = "sec1"
		m.detailLoading = true
		return m
	}

	tests := []struct {
		name  string
		setup func() model
		msg   resourceDetailMsg
		check func(t *testing.T, got model)
	}{
		{
			name:  "populates open detail",
			setup: openDetail,
			msg:   resourceDetailMsg{tab: tabSecrets, id: "sec1", lines: []string{"ARN: x"}},
			check: func(t *testing.T, got model) {
				if got.detailLoading {
					t.Error("detailLoading not cleared")
				}
				if len(got.detailLines) != 1 || got.detailLines[0] != "ARN: x" {
					t.Errorf("detailLines = %v, want [ARN: x]", got.detailLines)
				}
				if got.detailErr != nil {
					t.Errorf("detailErr = %v, want nil", got.detailErr)
				}
			},
		},
		{
			name:  "stores error",
			setup: openDetail,
			msg:   resourceDetailMsg{tab: tabSecrets, id: "sec1", err: errors.New("denied")},
			check: func(t *testing.T, got model) {
				if got.detailLoading {
					t.Error("detailLoading not cleared")
				}
				if got.detailErr == nil {
					t.Error("expected detailErr set")
				}
			},
		},
		{
			name:  "stale id ignored",
			setup: openDetail,
			msg:   resourceDetailMsg{tab: tabSecrets, id: "other", lines: []string{"leak"}},
			check: func(t *testing.T, got model) {
				if got.detailLines != nil {
					t.Errorf("detailLines = %v, want empty (stale msg must be dropped)", got.detailLines)
				}
				if !got.detailLoading {
					t.Error("detailLoading must stay true for the in-flight detail")
				}
			},
		},
		{
			name:  "closed pane ignored",
			setup: testModel,
			msg:   resourceDetailMsg{tab: tabSecrets, id: "sec1", lines: []string{"leak"}},
			check: func(t *testing.T, got model) {
				if got.detailRaw != "" || got.detailLines != nil {
					t.Error("detail state must stay empty after the pane was closed")
				}
			},
		},
		{
			name: "old generation ignored",
			setup: func() model {
				m := openDetail()
				m.loadGen = 1
				return m
			},
			msg: resourceDetailMsg{gen: 0, tab: tabSecrets, id: "sec1", lines: []string{"leak"}},
			check: func(t *testing.T, got model) {
				if got.detailLines != nil {
					t.Error("stale-generation msg must be dropped")
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			updated, _ := tt.setup().Update(tt.msg)
			tt.check(t, updated.(model))
		})
	}
}

func TestVTogglesSecretReveal(t *testing.T) {
	m := testModel()
	m.activeIdx = 3 // tabSecrets
	m.detailTab = tabSecrets
	m.detailID = "sec1"
	m.detailRaw = "hunter2"
	m.detailValueLoaded = true

	updated, cmd := m.Update(keyRunes('v'))
	got := updated.(model)
	if !got.detailReveal {
		t.Fatal("expected detailReveal true after first v")
	}
	if cmd != nil {
		t.Fatal("v with a fetched value must not refetch")
	}
	updated, _ = got.Update(keyRunes('v'))
	got = updated.(model)
	if got.detailReveal {
		t.Fatal("expected detailReveal false after second v")
	}

	// v outside detail mode is a no-op
	m = testModel()
	m.activeIdx = 3
	updated, _ = m.Update(keyRunes('v'))
	if updated.(model).detailReveal {
		t.Fatal("v without an open detail must not toggle reveal")
	}
}

func TestVFetchesSecretValueLazily(t *testing.T) {
	m := testModel()
	m.activeIdx = 3 // tabSecrets
	m.detailTab = tabSecrets
	m.detailID = "sec1"
	m.detailLines = []string{"ARN: x"}

	// First v with no fetched value dispatches the fetch instead of revealing.
	updated, cmd := m.Update(keyRunes('v'))
	got := updated.(model)
	if got.detailReveal {
		t.Fatal("v must not reveal before the value is fetched")
	}
	if !got.detailValueLoading {
		t.Fatal("expected detailValueLoading true after issuing the value load")
	}
	if cmd == nil {
		t.Fatal("expected value load cmd")
	}
	msg := cmd() // nil client must yield an error message, not a panic
	vm, ok := msg.(secretValueLoadedMsg)
	if !ok {
		t.Fatalf("msg = %T, want secretValueLoadedMsg", msg)
	}
	if vm.err == nil {
		t.Fatal("expected error from nil client, got nil")
	}

	// The error lands in detailValueErr and loading clears.
	updated, _ = got.Update(vm)
	got = updated.(model)
	if got.detailValueLoading {
		t.Error("detailValueLoading not cleared on error")
	}
	if got.detailValueErr == nil {
		t.Error("expected detailValueErr set")
	}

	// A successful value msg stores the value and reveals it.
	updated, _ = got.Update(secretValueLoadedMsg{id: "sec1", value: "hunter2"})
	got = updated.(model)
	if got.detailRaw != "hunter2" || !got.detailValueLoaded || !got.detailReveal {
		t.Fatalf("value not stored/revealed: raw=%q loaded=%v reveal=%v", got.detailRaw, got.detailValueLoaded, got.detailReveal)
	}
	if got.detailValueErr != nil {
		t.Errorf("detailValueErr = %v, want nil", got.detailValueErr)
	}

	// Further v presses toggle without refetching.
	updated, cmd = got.Update(keyRunes('v'))
	got = updated.(model)
	if got.detailReveal || cmd != nil {
		t.Fatal("v after fetch must toggle mask without a cmd")
	}

	// Stale value msgs for another secret are dropped.
	updated, _ = got.Update(secretValueLoadedMsg{id: "other", value: "leak"})
	if updated.(model).detailRaw != "hunter2" {
		t.Fatal("stale secret value must be dropped")
	}
}

func TestTabSwitchMasksSecretReveal(t *testing.T) {
	revealed := func() model {
		m := testModel()
		m.activeIdx = 3 // tabSecrets
		m.detailTab = tabSecrets
		m.detailID = "sec1"
		m.detailRaw = "hunter2"
		m.detailValueLoaded = true
		m.detailReveal = true
		return m
	}

	tests := []struct {
		name string
		key  tea.KeyMsg
	}{
		{name: "right", key: tea.KeyMsg{Type: tea.KeyRight}},
		{name: "left", key: tea.KeyMsg{Type: tea.KeyLeft}},
		{name: "digit", key: keyRunes('1')},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			updated, _ := revealed().Update(tt.key)
			got := updated.(model)
			if got.activeIdx == 3 {
				t.Fatal("expected the active tab to change")
			}
			if got.detailReveal {
				t.Fatal("reveal must drop when leaving the tab")
			}
			// Coming back must keep the value masked.
			updated, _ = got.Update(keyRunes('4'))
			got = updated.(model)
			if got.activeIdx != 3 {
				t.Fatalf("activeIdx = %d, want 3", got.activeIdx)
			}
			if got.detailReveal {
				t.Fatal("value must stay masked after returning to the tab")
			}
		})
	}
}

func TestStaleGenerationMsgsDropped(t *testing.T) {
	m := testModel()

	updated, _ := m.Update(profileSwitchedMsg{profile: "other"})
	got := updated.(model)
	if got.loadGen != 1 {
		t.Fatalf("loadGen = %d, want 1", got.loadGen)
	}

	// A flat-tab response issued before the switch must not repopulate the cache.
	stale := serviceDataMsg{gen: 0, result: serviceResult{tab: tabS3, items: []listRow{{ID: "b", Label: "b"}}}}
	updated, _ = got.Update(stale)
	got = updated.(model)
	if _, ok := got.services[tabS3]; ok {
		t.Error("stale serviceDataMsg must be dropped")
	}

	// An ECS services response from the old profile must not cache or promote.
	updated, _ = got.Update(ecsServicesLoadedMsg{gen: 0, cluster: "c1", services: []awsapp.ECSService{{Name: "s1"}}})
	got = updated.(model)
	if len(got.ecsServices) != 0 {
		t.Error("stale ecsServicesLoadedMsg must be dropped")
	}
	if got.ecsLevel != 0 {
		t.Errorf("ecsLevel = %d, want 0", got.ecsLevel)
	}
}

func TestECSLoadedMsgsForOtherSelectionDoNotPromote(t *testing.T) {
	m := testModel()
	m.ecsClusters = []awsapp.ECSCluster{{Name: "c0"}, {Name: "c1"}}

	// Services for a non-selected cluster cache but keep the level.
	updated, _ := m.Update(ecsServicesLoadedMsg{cluster: "c1", services: []awsapp.ECSService{{Name: "s1"}}})
	got := updated.(model)
	if len(got.ecsServices["c1"]) != 1 {
		t.Fatal("services for the other cluster must still be cached")
	}
	if got.ecsLevel != 0 {
		t.Fatalf("ecsLevel = %d, want 0 (other cluster must not yank the level)", got.ecsLevel)
	}

	// Tasks for a non-selected service cache but keep the level.
	got.ecsServices["c0"] = []awsapp.ECSService{{Name: "s0"}}
	got.ecsLevel = 1
	updated, _ = got.Update(ecsTasksLoadedMsg{cluster: "c0", service: "s9", tasks: []awsapp.ECSTask{{ID: "t1"}}})
	got = updated.(model)
	if len(got.ecsTasks["c0"]["s9"]) != 1 {
		t.Fatal("tasks for the other service must still be cached")
	}
	if got.ecsLevel != 1 {
		t.Fatalf("ecsLevel = %d, want 1", got.ecsLevel)
	}

	// A matching response still promotes.
	updated, _ = got.Update(ecsTasksLoadedMsg{cluster: "c0", service: "s0", tasks: []awsapp.ECSTask{{ID: "t1"}}})
	if updated.(model).ecsLevel != 2 {
		t.Fatal("matching tasks response must promote to level 2")
	}
}

func TestECSEnterClampsCachedCursor(t *testing.T) {
	m := testModel()
	m.activeIdx = 1 // tabECS
	m.ecsClusters = []awsapp.ECSCluster{{Name: "c1"}}
	m.ecsServices["c1"] = []awsapp.ECSService{{Name: "s1"}}
	m.ecsSelected[1] = 5

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	got := updated.(model)
	if got.ecsLevel != 1 || got.ecsSelected[1] != 0 {
		t.Fatalf("level/cursor = %d/%d, want 1/0", got.ecsLevel, got.ecsSelected[1])
	}

	got.ecsLoading = false // details load finished
	got.ecsTasks["c1"] = map[string][]awsapp.ECSTask{"s1": {{ID: "t1"}}}
	got.ecsSelected[2] = 7
	updated, _ = got.Update(tea.KeyMsg{Type: tea.KeyEnter})
	got = updated.(model)
	if got.ecsLevel != 2 || got.ecsSelected[2] != 0 {
		t.Fatalf("level/cursor = %d/%d, want 2/0", got.ecsLevel, got.ecsSelected[2])
	}
}

func TestECSViewFitsFlatFrameHeight(t *testing.T) {
	const width, height = 120, 30

	m := testModel()
	m.width = width
	m.height = height
	m.activeIdx = 1 // tabECS
	clusters := make([]awsapp.ECSCluster, 30)
	for i := range clusters {
		clusters[i] = awsapp.ECSCluster{Name: fmt.Sprintf("cluster%d", i)}
	}
	m.ecsClusters = clusters
	services := make([]awsapp.ECSService, 30)
	for i := range services {
		services[i] = awsapp.ECSService{Name: fmt.Sprintf("svc%d", i)}
	}
	m.ecsServices["cluster0"] = services
	ecsHeight := lipgloss.Height(m.View())

	flat := testModel()
	flat.width = width
	flat.height = height
	flat.activeIdx = 2 // tabS3
	items := make([]listRow, 30)
	for i := range items {
		items[i] = listRow{ID: fmt.Sprintf("b%d", i), Label: fmt.Sprintf("bucket%d", i)}
	}
	flat.services[tabS3] = serviceResult{tab: tabS3, loaded: true, items: items}
	flatHeight := lipgloss.Height(flat.View())

	if ecsHeight > flatHeight {
		t.Fatalf("ECS view height = %d exceeds flat-tab height %d", ecsHeight, flatHeight)
	}
}

func TestAccountsProfileListWindowed(t *testing.T) {
	m := testModel()
	m.width = 120
	m.height = 30
	m.activeIdx = 0 // tabAccounts
	m.services[tabAccounts] = serviceResult{tab: tabAccounts, loaded: true, items: []listRow{{Label: "Account ID: 123"}}}
	for i := 0; i < 50; i++ {
		m.profiles = append(m.profiles, fmt.Sprintf("profile%02d", i))
	}
	m.selectedProfile = 49

	view := m.View()
	if !strings.Contains(view, "→ profile49") {
		t.Error("selected profile must stay visible in the window")
	}
	if !strings.Contains(view, "of 50") {
		t.Error("expected overflow line for the windowed profile list")
	}
	if lipgloss.Height(view) > 30 {
		t.Errorf("Accounts view height = %d exceeds the 30-row terminal", lipgloss.Height(view))
	}
}

func TestECSTaskLogsFlow(t *testing.T) {
	m := testModel()
	m.activeIdx = 1 // tabECS
	m.ecsLevel = 2
	m.ecsClusters = []awsapp.ECSCluster{{Name: "c1"}}
	m.ecsServices["c1"] = []awsapp.ECSService{{Name: "s1"}}
	m.ecsTasks["c1"] = map[string][]awsapp.ECSTask{"s1": {{Arn: "arn:aws:ecs:task/t1", ID: "t1"}}}

	updated, cmd := m.Update(keyRunes('l'))
	got := updated.(model)
	if !got.ecsShowLogs {
		t.Fatal("expected logs overlay open after l")
	}
	if !got.ecsLoading {
		t.Fatal("expected ecsLoading true after issuing the logs load")
	}
	if cmd == nil {
		t.Fatal("expected logs load cmd")
	}
	msg := cmd() // nil client must yield an error message, not a panic
	if lm, ok := msg.(ecsLogsLoadedMsg); !ok || lm.err == nil {
		t.Fatalf("msg = %#v, want ecsLogsLoadedMsg with error", msg)
	}

	updated, _ = got.Update(ecsLogsLoadedMsg{taskArn: "arn:aws:ecs:task/t1", streams: []awsapp.ECSLogStream{{Container: "app", LogGroup: "g", LogStream: "s"}}})
	got = updated.(model)
	if got.ecsLoading {
		t.Error("ecsLoading not cleared")
	}
	if len(got.ecsLogs) != 1 {
		t.Fatalf("ecsLogs = %d streams, want 1", len(got.ecsLogs))
	}

	updated, _ = got.Update(tea.KeyMsg{Type: tea.KeyEsc})
	got = updated.(model)
	if got.ecsShowLogs {
		t.Error("esc must close the logs overlay")
	}
	if got.ecsLogsTaskArn != "" {
		t.Error("closing the overlay must clear ecsLogsTaskArn")
	}
	if got.ecsLevel != 2 {
		t.Errorf("ecsLevel = %d, want 2 (closing logs must not pop the level)", got.ecsLevel)
	}
}

func TestECSLogsStaleResponsesDropped(t *testing.T) {
	tests := []struct {
		name  string
		setup func(m *model)
		msg   ecsLogsLoadedMsg
	}{
		{
			name: "different task arn",
			setup: func(m *model) {
				m.ecsShowLogs = true
				m.ecsLogsTaskArn = "arn1"
			},
			msg: ecsLogsLoadedMsg{taskArn: "arn2", streams: []awsapp.ECSLogStream{{Container: "app"}}},
		},
		{
			name:  "overlay closed",
			setup: func(m *model) {},
			msg:   ecsLogsLoadedMsg{taskArn: "arn1", streams: []awsapp.ECSLogStream{{Container: "app"}}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := testModel()
			m.ecsLoading = true
			tt.setup(&m)

			updated, _ := m.Update(tt.msg)
			got := updated.(model)
			if got.ecsLoading {
				t.Error("ecsLoading must clear even for dropped responses")
			}
			if got.ecsLogs != nil {
				t.Error("stale log streams must be dropped")
			}
		})
	}
}
