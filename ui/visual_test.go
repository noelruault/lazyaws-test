package ui

// Visual harness: the TUI analogue of a browser screenshot test. A bubbletea
// model is pure Update+View, so the "screenshot" is the View() string. Each
// scenario builds a model, drives real messages/keystrokes through Update, then
// captures the rendered frame. Every frame is checked against fit invariants
// (nothing wider than the terminal, nothing taller than the terminal) and
// snapshotted to testdata/*.golden. Regenerate goldens with UPDATE_GOLDEN=1.
//
// Fake AWS data is injected via the real *LoadedMsg messages the network cmds
// would produce, so everything except the network call itself is exercised.

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	awsapp "github.com/noelruault/lazyaws/apps/aws"
)

const (
	vWidth  = 90
	vHeight = 30
)

var ansiRE = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// visualModel is the real 7-tab model, with no AWS client, sized for capture.
func visualModel() model {
	return model{
		tabs:        []appTab{tabAccounts, tabECS, tabECR, tabEKS, tabEC2, tabS3, tabSecrets},
		services:    make(map[appTab]serviceResult),
		loading:     make(map[appTab]bool),
		cursors:     make(map[appTab]int),
		ecsServices: map[string][]awsapp.ECSService{},
		ecsTasks:    map[string]map[string][]awsapp.ECSTask{},
		ecsDetails:  map[string]*awsapp.ECSClusterData{},
		ecsSelected: []int{0, 0, 0},
		width:       vWidth,
		height:      vHeight,
	}
}

func tabIndex(m model, t appTab) int {
	for i, tab := range m.tabs {
		if tab == t {
			return i
		}
	}
	return 0
}

func rows(labels ...string) []listRow {
	out := make([]listRow, len(labels))
	for i, l := range labels {
		out[i] = listRow{ID: l, Label: l}
	}
	return out
}

func manyRows(n int) []listRow {
	out := make([]listRow, n)
	for i := 0; i < n; i++ {
		out[i] = listRow{ID: itoa(i), Label: "resource-" + itoa(i)}
	}
	return out
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var b [20]byte
	p := len(b)
	for i > 0 {
		p--
		b[p] = byte('0' + i%10)
		i /= 10
	}
	return string(b[p:])
}

// drive applies msgs through the real Update and returns the final model.
// Returned commands are discarded, so no network call ever runs.
func drive(m model, msgs ...tea.Msg) model {
	var tm tea.Model = m
	for _, msg := range msgs {
		tm, _ = tm.Update(msg)
	}
	return tm.(model)
}

func key(s string) tea.KeyMsg {
	switch s {
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	default:
		return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
	}
}

// selectTab returns the digit key that activates tab t (tabs 1-7).
func selectTab(m model, t appTab) tea.KeyMsg {
	return key(itoa(tabIndex(m, t) + 1))
}

func ts(s string) *time.Time { v, _ := time.Parse("2006-01-02", s); return &v }

// --- scenario catalogue ---

type scenario struct {
	name  string
	build func() model
}

func scenarios() []scenario {
	sc := []scenario{
		{"accounts-loaded", func() model {
			m := visualModel()
			m.profiles = []string{"default", "staging", "prod"}
			m.services[tabAccounts] = serviceResult{tab: tabAccounts, loaded: true,
				items: []listRow{{Label: "Account ID: 123456789012"}, {Label: "Region: eu-west-1"}}}
			return m
		}},
		{"accounts-no-creds", func() model {
			m := visualModel()
			m.profiles = []string{"default", "staging"}
			m.services[tabAccounts] = serviceResult{tab: tabAccounts, loaded: true, items: []listRow{}}
			return m
		}},
		{"accounts-many-profiles", func() model {
			m := visualModel()
			for i := 0; i < 40; i++ {
				m.profiles = append(m.profiles, "profile-"+itoa(i))
			}
			m.selectedProfile = 25
			m.services[tabAccounts] = serviceResult{tab: tabAccounts, loaded: true,
				items: []listRow{{Label: "Account ID: 123456789012"}}}
			return m
		}},
		{"list-loaded-short", func() model {
			m := drive(visualModel(), selectTab(visualModel(), tabS3))
			m.services[tabS3] = serviceResult{tab: tabS3, loaded: true, items: rows("bucket-a", "bucket-b", "bucket-c")}
			return m
		}},
		{"list-loaded-overflow", func() model {
			m := drive(visualModel(), selectTab(visualModel(), tabEC2))
			m.services[tabEC2] = serviceResult{tab: tabEC2, loaded: true, items: manyRows(60)}
			m.cursors[tabEC2] = 40
			return m
		}},
		{"list-empty", func() model {
			m := drive(visualModel(), selectTab(visualModel(), tabS3))
			m.services[tabS3] = serviceResult{tab: tabS3, loaded: true, items: []listRow{}}
			return m
		}},
		{"list-loading", func() model {
			m := drive(visualModel(), selectTab(visualModel(), tabEKS))
			m.loading[tabEKS] = true
			return m
		}},
		{"list-load-error", func() model {
			m := drive(visualModel(), selectTab(visualModel(), tabS3))
			m.services[tabS3] = serviceResult{tab: tabS3, loaded: true, err: errString("AccessDenied: s3:ListAllMyBuckets")}
			return m
		}},
		{"client-error", func() model {
			m := drive(visualModel(), selectTab(visualModel(), tabEC2))
			m.clientErr = errString("no AWS region configured: set region in ~/.aws/config, AWS_REGION, or -region")
			return m
		}},
		{"secrets-loaded", func() model {
			m := drive(visualModel(), selectTab(visualModel(), tabSecrets))
			m.services[tabSecrets] = serviceResult{tab: tabSecrets, loaded: true, items: rows("prod/db", "prod/api-key", "staging/token")}
			return m
		}},
		{"secret-detail-masked", func() model {
			return secretsWithDetail() // pane open, value not yet revealed
		}},
		{"secret-detail-revealed", func() model {
			m := secretsWithDetail()
			m = drive(m, key("v"), secretValueLoadedMsg{gen: 0, id: "prod/db", value: "{\n  \"user\": \"admin\",\n  \"pass\": \"hunter2\"\n}"})
			return m
		}},
		{"secret-detail-value-error", func() model {
			m := secretsWithDetail()
			m = drive(m, key("v"), secretValueLoadedMsg{gen: 0, id: "prod/db", err: errString("AccessDenied: secretsmanager:GetSecretValue")})
			return m
		}},
		{"ecs-clusters", func() model { return ecsAt(0) }},
		{"ecs-services", func() model { return ecsAt(1) }},
		{"ecs-tasks", func() model { return ecsAt(2) }},
		{"ecs-empty", func() model {
			m := drive(visualModel(), selectTab(visualModel(), tabECS))
			return drive(m, ecsClustersLoadedMsg{gen: 0, clusters: nil})
		}},
		{"ecs-error", func() model {
			m := drive(visualModel(), selectTab(visualModel(), tabECS))
			return drive(m, ecsClustersLoadedMsg{gen: 0, err: errString("AccessDenied: ecs:ListClusters")})
		}},
		{"ecs-logs", func() model {
			m := ecsAt(2)
			m = drive(m, key("l"), ecsLogsLoadedMsg{gen: 0, taskArn: "arn:task:0", streams: []awsapp.ECSLogStream{{
				Container: "app", LogGroup: "/ecs/prod", LogStream: "app/0",
				Events: []awsapp.ECSLogEvent{
					{Timestamp: *ts("2026-07-07"), Message: "server started on :8080"},
					{Timestamp: *ts("2026-07-07"), Message: "GET /healthz 200"},
				},
			}}})
			return m
		}},
		{"ecs-logs-error", func() model {
			m := ecsAt(2)
			return drive(m, key("l"), ecsLogsLoadedMsg{gen: 0, taskArn: "arn:task:0", err: errString("no log stream found for task")})
		}},
	}
	return sc
}

func secretsWithDetail() model {
	m := drive(visualModel(), selectTab(visualModel(), tabSecrets))
	m.services[tabSecrets] = serviceResult{tab: tabSecrets, loaded: true, items: rows("prod/db", "prod/api-key")}
	// Enter routes through loadSecretDetailCmd, which sets detailTab/detailID so
	// the guarded resourceDetailMsg handler accepts the response (metadata only;
	// the value is fetched lazily on the first v press).
	m = drive(m, key("enter"))
	return drive(m, resourceDetailMsg{gen: 0, tab: tabSecrets, id: "prod/db",
		lines: []string{"ARN: arn:aws:secretsmanager:eu-west-1:123:secret:prod/db", "Description: prod database creds", "Last changed: 2026-07-01"}})
}

// ecsAt returns a model drilled to level (0 clusters, 1 services, 2 tasks).
func ecsAt(level int) model {
	m := drive(visualModel(), selectTab(visualModel(), tabECS))
	clusters := []awsapp.ECSCluster{
		{Name: "prod", Status: "ACTIVE", RunningTasksCount: 12, ActiveServicesCount: 4},
		{Name: "staging", Status: "ACTIVE", RunningTasksCount: 3, ActiveServicesCount: 2},
	}
	m = drive(m, ecsClustersLoadedMsg{gen: 0, clusters: clusters})
	if level == 0 {
		return m
	}
	svcs := []awsapp.ECSService{
		{Name: "api", Status: "ACTIVE", DesiredCount: 3, RunningCount: 3, LaunchType: "FARGATE", TaskDefinition: "api:42"},
		{Name: "worker", Status: "ACTIVE", DesiredCount: 2, RunningCount: 2, LaunchType: "FARGATE", TaskDefinition: "worker:17"},
	}
	m = drive(m, ecsServicesLoadedMsg{gen: 0, cluster: "prod", services: svcs},
		ecsDetailsLoadedMsg{gen: 0, cluster: "prod", data: &awsapp.ECSClusterData{Services: svcs, Tags: map[string]string{"env": "prod", "team": "platform"}}})
	if level == 1 {
		return m
	}
	tasks := []awsapp.ECSTask{
		{Arn: "arn:task:0", ID: "abc123", Status: "RUNNING", Health: "HEALTHY", CPU: "256", Memory: "512"},
		{Arn: "arn:task:1", ID: "def456", Status: "RUNNING", Health: "HEALTHY", CPU: "256", Memory: "512"},
	}
	m = drive(m, ecsTasksLoadedMsg{gen: 0, cluster: "prod", service: "api", tasks: tasks})
	return m
}

type errString string

func (e errString) Error() string { return string(e) }

// --- the test ---

func TestVisualGallery(t *testing.T) {
	update := os.Getenv("UPDATE_GOLDEN") != ""
	dir := filepath.Join("testdata")
	if update {
		_ = os.MkdirAll(dir, 0o755)
	}

	for _, s := range scenarios() {
		t.Run(s.name, func(t *testing.T) {
			frame := s.build().View()
			checkFrameFits(t, s.name, frame, vWidth, vHeight)

			plain := ansiRE.ReplaceAllString(frame, "")
			golden := filepath.Join(dir, s.name+".golden")
			if update {
				if err := os.WriteFile(golden, []byte(plain), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatalf("missing golden %s (run UPDATE_GOLDEN=1): %v", golden, err)
			}
			if string(want) != plain {
				t.Errorf("frame changed for %s; run UPDATE_GOLDEN=1 to review.\n--- got ---\n%s", s.name, plain)
			}
		})
	}
}

// checkFrameFits asserts no line is wider than the terminal and the whole frame
// is no taller than the terminal, the two ways a TUI frame visibly breaks.
func checkFrameFits(t *testing.T, name, frame string, w, h int) {
	t.Helper()
	lines := strings.Split(strings.TrimRight(frame, "\n"), "\n")
	if len(lines) > h {
		t.Errorf("%s: frame is %d lines, exceeds terminal height %d (top scrolls off screen)", name, len(lines), h)
	}
	for i, ln := range lines {
		if lw := lipgloss.Width(ln); lw > w {
			t.Errorf("%s: line %d width %d exceeds terminal width %d: %q", name, i, lw, w, ansiRE.ReplaceAllString(ln, ""))
		}
	}
}

// TestVisualFits re-renders every scenario at a range of terminal sizes and
// asserts the frame stays within bounds. This is where overflow bugs surface:
// a frame that fits at 90x30 can spill off a laptop-sized 80x24 or a split pane.
func TestVisualFits(t *testing.T) {
	sizes := []struct{ w, h int }{{90, 30}, {80, 24}, {60, 18}, {100, 40}}
	for _, s := range scenarios() {
		for _, sz := range sizes {
			t.Run(s.name+"-"+itoa(sz.w)+"x"+itoa(sz.h), func(t *testing.T) {
				m := drive(s.build(), tea.WindowSizeMsg{Width: sz.w, Height: sz.h})
				checkFrameFits(t, s.name, m.View(), sz.w, sz.h)
			})
		}
	}
}
