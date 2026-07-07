package ui

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	awsapp "github.com/noelruault/lazyaws/apps/aws"
	"github.com/noelruault/lazyaws/config"
)

type appTab string

const (
	tabAccounts appTab = "Accounts"
	tabEC2      appTab = "EC2"
	tabECR      appTab = "ECR"
	tabECS      appTab = "ECS"
	tabEKS      appTab = "EKS"
	tabS3       appTab = "S3"
	tabSecrets  appTab = "Secrets"
)

type serviceLoader struct {
	tab    appTab
	label  string
	loader func(context.Context, *awsapp.Client) ([]listRow, error)
}

var serviceTabs = []serviceLoader{
	{tab: tabAccounts, label: "Accounts", loader: loadAccountData},
	{tab: tabECR, label: "ECR", loader: loadECRData},
	{tab: tabS3, label: "S3", loader: loadS3Data},
	{tab: tabEC2, label: "EC2", loader: loadEC2Data},
	{tab: tabEKS, label: "EKS", loader: loadEKSData},
	{tab: tabSecrets, label: "Secrets", loader: loadSecretsData},
}

type serviceResult struct {
	tab    appTab
	label  string
	items  []listRow
	err    error
	loaded bool
}

// Every async data msg carries the loadGen it was issued under so handlers can
// drop responses that raced a profile switch.
type serviceDataMsg struct {
	gen    int
	result serviceResult
}

type profileSwitchedMsg struct {
	client  *awsapp.Client
	profile string
	err     error
}

type ecsClustersLoadedMsg struct {
	gen      int
	clusters []awsapp.ECSCluster
	err      error
}

type ecsServicesLoadedMsg struct {
	gen      int
	cluster  string
	services []awsapp.ECSService
	err      error
}

type ecsTasksLoadedMsg struct {
	gen     int
	cluster string
	service string
	tasks   []awsapp.ECSTask
	err     error
}

type ecsDetailsLoadedMsg struct {
	gen     int
	cluster string
	data    *awsapp.ECSClusterData
	err     error
}

type ecsLogsLoadedMsg struct {
	gen     int
	taskArn string
	streams []awsapp.ECSLogStream
	err     error
}

// resourceDetailMsg carries the loaded metadata for a flat tab row; the
// sensitive value arrives separately via secretValueLoadedMsg on reveal.
type resourceDetailMsg struct {
	gen   int
	tab   appTab
	id    string
	lines []string
	err   error
}

// secretValueLoadedMsg carries the lazily fetched secret value for the open detail.
type secretValueLoadedMsg struct {
	gen   int
	id    string
	value string
	err   error
}

type model struct {
	tabs            []appTab
	activeIdx       int
	width           int
	height          int
	client          *awsapp.Client
	clientErr       error
	appCfg          config.Config
	profiles        []string
	selectedProfile int
	currentProfile  string
	// loadGen is bumped on profile switch; async msgs stamped with an older gen are dropped.
	loadGen int

	ecsClusters  []awsapp.ECSCluster
	ecsServices  map[string][]awsapp.ECSService
	ecsTasks     map[string]map[string][]awsapp.ECSTask
	ecsDetails   map[string]*awsapp.ECSClusterData
	ecsLevel     int   // 0=clusters,1=services,2=tasks
	ecsSelected  []int // per level
	ecsLoading   bool
	ecsErr       error
	ecsDetailTab int

	// task logs overlay at ecsLevel 2
	ecsLogs        []awsapp.ECSLogStream
	ecsShowLogs    bool
	ecsLogsScroll  int
	ecsLogsTaskArn string // task the open overlay belongs to, "" when closed

	// detail pane state for flat tabs (currently only Secrets); detailRaw holds the sensitive value, fetched lazily on reveal and rendered only when detailReveal
	detailTab          appTab // tab the open detail belongs to, "" when closed
	detailID           string
	detailLines        []string
	detailRaw          string
	detailErr          error
	detailLoading      bool
	detailReveal       bool
	detailValueLoaded  bool
	detailValueLoading bool
	detailValueErr     error

	services map[appTab]serviceResult
	loading  map[appTab]bool
	// per-tab list cursor, kept in a map so writes survive value-receiver copies
	cursors map[appTab]int
}

// Run starts the Bubble Tea program.
func Run(cfg config.Config) error {
	p := tea.NewProgram(initialModel(cfg), tea.WithAltScreen())
	_, err := p.Run()
	return err
}

func initialModel(cfg config.Config) model {
	ctx := context.Background()
	client, clientErr := awsapp.NewClient(ctx, &awsapp.Config{Region: cfg.Region})

	m := model{
		tabs:            []appTab{tabAccounts, tabECS, tabECR, tabEKS, tabEC2, tabS3, tabSecrets},
		services:        make(map[appTab]serviceResult),
		loading:         make(map[appTab]bool),
		cursors:         make(map[appTab]int),
		client:          client,
		clientErr:       clientErr,
		appCfg:          cfg,
		currentProfile:  os.Getenv("AWS_PROFILE"),
		selectedProfile: 0,
		ecsServices:     map[string][]awsapp.ECSService{},
		ecsTasks:        map[string]map[string][]awsapp.ECSTask{},
		ecsSelected:     []int{0, 0, 0},
		ecsDetails:      map[string]*awsapp.ECSClusterData{},
		ecsDetailTab:    0,
	}

	return m
}

func (m model) Init() tea.Cmd {
	// Only load accounts on startup so we have identity quickly.
	return m.ensureLoaded(tabAccounts)
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q":
			return m, tea.Quit
		case "right", "ctrl+f":
			m.setActiveTab((m.activeIdx + 1) % len(m.tabs))
			return m, m.ensureLoaded(m.tabs[m.activeIdx])
		case "left", "ctrl+b":
			if m.tabs[m.activeIdx] == tabECS && m.ecsShowLogs {
				m.closeECSLogs()
				return m, nil
			}
			if m.tabs[m.activeIdx] == tabECS && m.ecsLevel > 0 {
				m.ecsLevel--
				return m, nil
			}
			m.setActiveTab((m.activeIdx - 1 + len(m.tabs)) % len(m.tabs))
			return m, m.ensureLoaded(m.tabs[m.activeIdx])
		case "tab":
			if m.tabs[m.activeIdx] == tabECS {
				m.shiftECSDetailTab(1)
			}
			return m, nil
		case "shift+tab":
			if m.tabs[m.activeIdx] == tabECS {
				m.shiftECSDetailTab(-1)
			}
			return m, nil
		case "esc", "backspace", "h":
			// Closes an open detail or logs overlay, else pops one ECS level; otherwise a no-op so it never quits.
			if m.detailTab != "" && m.detailTab == m.tabs[m.activeIdx] {
				m.closeDetail()
				return m, nil
			}
			if m.tabs[m.activeIdx] == tabECS {
				if m.ecsShowLogs {
					m.closeECSLogs()
				} else if m.ecsLevel > 0 {
					m.ecsLevel--
				}
			}
			return m, nil
		case "r":
			return m, m.refreshActiveTab()
		case "v":
			// Toggles the secret value reveal in the Secrets detail pane, fetching the value lazily on first reveal.
			if m.tabs[m.activeIdx] == tabSecrets && m.detailTab == tabSecrets {
				if m.detailValueLoaded {
					m.detailReveal = !m.detailReveal
					return m, nil
				}
				if m.detailValueLoading || m.detailLoading || m.detailID == "" {
					return m, nil
				}
				return m, m.loadSecretValueCmd(m.detailID)
			}
			return m, nil
		case "l":
			// Opens the task logs overlay for the selected ECS task.
			if m.tabs[m.activeIdx] == tabECS && m.ecsLevel == 2 && !m.ecsLoading {
				arn := m.ecsCurrentTaskArn()
				if arn == "" {
					return m, nil
				}
				m.ecsShowLogs = true
				m.ecsLogs = nil
				m.ecsLogsScroll = 0
				m.ecsLogsTaskArn = arn
				return m, m.loadECSTaskLogsCmd(m.ecsCurrentClusterName(), arn)
			}
			return m, nil
		case "pgup", "pgdown":
			if m.tabs[m.activeIdx] == tabECS && m.ecsShowLogs {
				delta := m.listHeight()
				if msg.String() == "pgup" {
					delta = -delta
				}
				m.ecsLogsMove(delta)
			}
			return m, nil
		case "up", "k":
			switch m.tabs[m.activeIdx] {
			case tabAccounts:
				if len(m.profiles) > 0 {
					m.selectedProfile--
					if m.selectedProfile < 0 {
						m.selectedProfile = len(m.profiles) - 1
					}
				}
			case tabECS:
				if m.ecsShowLogs {
					m.ecsLogsMove(-1)
				} else {
					m.ecsMove(-1)
				}
			default:
				m.moveCursor(-1)
			}
			return m, nil
		case "down", "j":
			switch m.tabs[m.activeIdx] {
			case tabAccounts:
				if len(m.profiles) > 0 {
					m.selectedProfile++
					if m.selectedProfile >= len(m.profiles) {
						m.selectedProfile = 0
					}
				}
			case tabECS:
				if m.ecsShowLogs {
					m.ecsLogsMove(1)
				} else {
					m.ecsMove(1)
				}
			default:
				m.moveCursor(1)
			}
			return m, nil
		case "enter":
			if m.tabs[m.activeIdx] == tabAccounts {
				if len(m.profiles) > 0 && m.selectedProfile >= 0 && m.selectedProfile < len(m.profiles) {
					return m, m.switchProfileCmd(m.profiles[m.selectedProfile])
				}
				return m, nil
			}
			if m.tabs[m.activeIdx] == tabECS {
				return m, m.ecsEnter()
			}
			if m.tabs[m.activeIdx] == tabSecrets && m.detailTab == "" {
				res := m.services[tabSecrets]
				c := m.cursors[tabSecrets]
				if res.loaded && c >= 0 && c < len(res.items) && res.items[c].ID != "" {
					return m, m.loadSecretDetailCmd(res.items[c].ID)
				}
			}
			return m, nil
		case "1", "2", "3", "4", "5", "6", "7":
			n := int(msg.String()[0] - '1')
			if n < len(m.tabs) {
				m.setActiveTab(n)
				return m, m.ensureLoaded(m.tabs[m.activeIdx])
			}
			return m, nil
		}
	case serviceDataMsg:
		if msg.gen != m.loadGen {
			return m, nil
		}
		m.loading[msg.result.tab] = false
		msg.result.loaded = true
		m.services[msg.result.tab] = msg.result
		if msg.result.tab == tabAccounts && len(m.profiles) == 0 {
			m.profiles = listAWSProfiles()
		}
	case profileSwitchedMsg:
		if msg.err != nil {
			m.clientErr = msg.err
			return m, nil
		}
		m.client = msg.client
		m.clientErr = nil
		m.currentProfile = msg.profile
		// Invalidate in-flight loads, then reset data caches so other tabs reload under the new profile.
		m.loadGen++
		m.services = make(map[appTab]serviceResult)
		m.loading = make(map[appTab]bool)
		m.cursors = make(map[appTab]int)
		m.ecsClusters = nil
		m.ecsServices = map[string][]awsapp.ECSService{}
		m.ecsTasks = map[string]map[string][]awsapp.ECSTask{}
		m.ecsDetails = map[string]*awsapp.ECSClusterData{}
		m.ecsLevel = 0
		m.ecsSelected = []int{0, 0, 0}
		m.ecsErr = nil
		m.ecsLoading = false
		m.ecsDetailTab = 0
		m.ecsLogs = nil
		m.ecsShowLogs = false
		m.ecsLogsScroll = 0
		m.ecsLogsTaskArn = ""
		m.closeDetail()
		// Reload accounts after switching.
		return m, m.ensureLoaded(tabAccounts)
	case ecsClustersLoadedMsg:
		if msg.gen != m.loadGen {
			return m, nil
		}
		m.ecsLoading = false
		m.ecsErr = msg.err
		if msg.err == nil {
			m.ecsClusters = msg.clusters
			m.ecsSelected[0] = 0
		}
	case ecsServicesLoadedMsg:
		if msg.gen != m.loadGen {
			return m, nil
		}
		m.ecsLoading = false
		if m.ecsServices == nil {
			m.ecsServices = map[string][]awsapp.ECSService{}
		}
		m.ecsErr = msg.err
		if msg.err == nil {
			m.ecsServices[msg.cluster] = msg.services
			// Only promote the level when the response is for the selected cluster.
			if msg.cluster == m.ecsCurrentClusterName() {
				m.ecsSelected[1] = 0
				m.ecsLevel = 1
			}
		}
	case ecsTasksLoadedMsg:
		if msg.gen != m.loadGen {
			return m, nil
		}
		m.ecsLoading = false
		if m.ecsTasks == nil {
			m.ecsTasks = map[string]map[string][]awsapp.ECSTask{}
		}
		m.ecsErr = msg.err
		if msg.err == nil {
			if m.ecsTasks[msg.cluster] == nil {
				m.ecsTasks[msg.cluster] = map[string][]awsapp.ECSTask{}
			}
			m.ecsTasks[msg.cluster][msg.service] = msg.tasks
			// Only promote the level when the response is for the selected cluster/service.
			if msg.cluster == m.ecsCurrentClusterName() && msg.service == m.ecsCurrentServiceName() {
				m.ecsSelected[2] = 0
				m.ecsLevel = 2
			}
		}
	case ecsDetailsLoadedMsg:
		if msg.gen != m.loadGen {
			return m, nil
		}
		m.ecsLoading = false
		m.ecsErr = msg.err
		// Keep partial data even when some sections failed.
		if msg.data != nil {
			if m.ecsDetails == nil {
				m.ecsDetails = map[string]*awsapp.ECSClusterData{}
			}
			m.ecsDetails[msg.cluster] = msg.data
		}
	case ecsLogsLoadedMsg:
		if msg.gen != m.loadGen {
			return m, nil
		}
		m.ecsLoading = false
		// Drop responses for a closed overlay or a different task.
		if !m.ecsShowLogs || msg.taskArn != m.ecsLogsTaskArn {
			return m, nil
		}
		m.ecsErr = msg.err
		if msg.err == nil {
			m.ecsLogs = msg.streams
			m.ecsLogsScroll = 0
		}
	case resourceDetailMsg:
		// Drop stale responses for an old generation, a closed or a different detail.
		if msg.gen != m.loadGen || msg.tab != m.detailTab || msg.id != m.detailID {
			return m, nil
		}
		m.detailLoading = false
		m.detailLines = msg.lines
		m.detailErr = msg.err
	case secretValueLoadedMsg:
		if msg.gen != m.loadGen || m.detailTab != tabSecrets || msg.id != m.detailID {
			return m, nil
		}
		m.detailValueLoading = false
		if msg.err != nil {
			m.detailValueErr = msg.err
			return m, nil
		}
		m.detailValueErr = nil
		m.detailRaw = msg.value
		m.detailValueLoaded = true
		m.detailReveal = true
	}

	return m, nil
}

// setActiveTab switches the active flat tab, dropping the transient secret reveal so a value never stays visible across tab switches.
func (m *model) setActiveTab(idx int) {
	if idx != m.activeIdx {
		m.detailReveal = false
	}
	m.activeIdx = idx
}

// closeECSLogs closes the task logs overlay and forgets its task so late responses are dropped.
func (m *model) closeECSLogs() {
	m.ecsShowLogs = false
	m.ecsLogsTaskArn = ""
}

// closeDetail resets the flat-tab detail pane state.
func (m *model) closeDetail() {
	m.detailTab = ""
	m.detailID = ""
	m.detailLines = nil
	m.detailRaw = ""
	m.detailErr = nil
	m.detailLoading = false
	m.detailReveal = false
	m.detailValueLoaded = false
	m.detailValueLoading = false
	m.detailValueErr = nil
}

func (m *model) ensureLoaded(t appTab) tea.Cmd {
	if t == tabECS {
		if m.ecsClusters != nil || m.ecsLoading {
			return nil
		}
		return m.loadECSClustersCmd()
	}
	if m.loading[t] || m.services[t].loaded {
		return nil
	}
	var svc serviceLoader
	for _, s := range serviceTabs {
		if s.tab == t {
			svc = s
			break
		}
	}
	if t == tabAccounts {
		m.profiles = listAWSProfiles()
		if m.selectedProfile >= len(m.profiles) {
			m.selectedProfile = len(m.profiles) - 1
		}
		if m.selectedProfile < 0 {
			m.selectedProfile = 0
		}
	}
	return m.loadServiceCmd(svc)
}

// refreshActiveTab drops the active tab's cached data and re-issues its loader.
func (m *model) refreshActiveTab() tea.Cmd {
	t := m.tabs[m.activeIdx]
	if t == tabECS {
		m.ecsErr = nil
		if m.ecsShowLogs {
			arn := m.ecsCurrentTaskArn()
			if arn == "" {
				return nil
			}
			m.ecsLogs = nil
			m.ecsLogsTaskArn = arn
			return m.loadECSTaskLogsCmd(m.ecsCurrentClusterName(), arn)
		}
		switch m.ecsLevel {
		case 0:
			m.ecsClusters = nil
			return m.loadECSClustersCmd()
		case 1:
			cluster := m.ecsCurrentClusterName()
			if cluster == "" {
				return nil
			}
			delete(m.ecsServices, cluster)
			delete(m.ecsDetails, cluster)
			return tea.Batch(m.loadECSServicesCmd(cluster), m.loadECSDetailsCmd(cluster))
		default:
			cluster := m.ecsCurrentClusterName()
			service := m.ecsCurrentServiceName()
			if cluster == "" || service == "" {
				return nil
			}
			if m.ecsTasks[cluster] != nil {
				delete(m.ecsTasks[cluster], service)
			}
			return m.loadECSTasksCmd(cluster, service)
		}
	}
	delete(m.services, t)
	delete(m.loading, t)
	delete(m.cursors, t)
	return m.ensureLoaded(t)
}

func (m model) loadServiceCmd(svc serviceLoader) tea.Cmd {
	if svc.loader == nil {
		return nil
	}
	m.loading[svc.tab] = true
	gen, client, clientErr := m.loadGen, m.client, m.clientErr
	return func() tea.Msg {
		timeoutCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		res := serviceResult{
			tab:   svc.tab,
			label: svc.label,
		}
		if clientErr != nil {
			res.err = clientErr
		} else if client == nil {
			res.err = fmt.Errorf("AWS client not initialized")
		} else {
			res.items, res.err = svc.loader(timeoutCtx, client)
		}
		return serviceDataMsg{gen: gen, result: res}
	}
}

func (m model) switchProfileCmd(profile string) tea.Cmd {
	return func() tea.Msg {
		timeoutCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		client, err := awsapp.NewClientWithProfile(timeoutCtx, profile, m.appCfg.Region)
		return profileSwitchedMsg{
			client:  client,
			profile: profile,
			err:     err,
		}
	}
}

// Below this the 7-tab bar plus a list plus footer cannot fit; show a notice
// sized exactly to the terminal instead of letting the frame scroll off.
const (
	minWidth  = 70
	minHeight = 20
)

func (m model) View() string {
	if m.width > 0 && (m.width < minWidth || m.height < minHeight) {
		msg := fmt.Sprintf("Terminal too small.\nResize to at least %d×%d (now %d×%d).", minWidth, minHeight, m.width, m.height)
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, msg)
	}

	var doc strings.Builder
	doc.WriteString(renderTabsView(m) + "\n\n")

	active := m.tabs[m.activeIdx]
	switch active {
	case tabECS:
		doc.WriteString(m.renderECSView())
	default:
		doc.WriteString(m.renderServiceView(active))
	}

	if footer := renderFooter(m); footer != "" {
		doc.WriteString("\n\n" + footer)
	}

	outer := docStyle
	if m.width > 0 {
		outer = outer.MaxWidth(m.width)
	}
	return outer.Render(doc.String())
}

// helpFor returns the key help line for a tab, adapted to the current mode.
func (m model) helpFor(t appTab) string {
	switch t {
	case tabECS:
		if m.ecsShowLogs {
			return "↑/↓ or PgUp/PgDn scroll. Esc/Backspace back. r reload. q quit."
		}
		return "←/→ or 1-7 switch tabs. ↑/↓ move, Enter drill, l task logs, Esc/Backspace up, Tab detail tabs, r refresh, q quit."
	case tabSecrets:
		if m.detailTab == tabSecrets {
			return "v reveal/hide value. Esc/Backspace back. q quit."
		}
		return "←/→ or 1-7 switch tabs. ↑/↓ move, Enter details, r refresh, q quit."
	}
	return "←/→ or 1-7 switch tabs. ↑/↓ move, Enter select, r refresh, q quit."
}

// ECS helpers and view
func (m *model) shiftECSDetailTab(delta int) {
	tabs := len(ecsDetailTabs)
	if tabs == 0 {
		return
	}
	m.ecsDetailTab = (m.ecsDetailTab + delta + tabs) % tabs
}

// moveCursor moves the active flat tab's list cursor, wrapping around.
func (m *model) moveCursor(delta int) {
	t := m.tabs[m.activeIdx]
	n := len(m.services[t].items)
	if n == 0 {
		return
	}
	if m.cursors == nil {
		m.cursors = make(map[appTab]int)
	}
	m.cursors[t] = (m.cursors[t] + delta + n) % n
}

func (m *model) ecsMove(delta int) {
	listLen := m.ecsCurrentListLength()
	if listLen == 0 {
		return
	}
	level := m.ecsLevel
	m.ecsSelected[level] = (m.ecsSelected[level] + delta + listLen) % listLen
}

func (m *model) ecsEnter() tea.Cmd {
	if m.ecsLoading {
		return nil
	}
	if m.ecsLevel == 0 {
		cluster := m.ecsCurrentClusterName()
		if cluster == "" {
			return nil
		}
		if services, ok := m.ecsServices[cluster]; ok {
			m.ecsLevel = 1
			if m.ecsSelected[1] >= len(services) {
				m.ecsSelected[1] = 0
			}
			return m.loadECSDetailsCmd(cluster)
		}
		return tea.Batch(m.loadECSServicesCmd(cluster), m.loadECSDetailsCmd(cluster))
	}
	if m.ecsLevel == 1 {
		cluster := m.ecsCurrentClusterName()
		service := m.ecsCurrentServiceName()
		if cluster == "" || service == "" {
			return nil
		}
		if taskMap, ok := m.ecsTasks[cluster]; ok {
			if tasks, exists := taskMap[service]; exists {
				m.ecsLevel = 2
				if m.ecsSelected[2] >= len(tasks) {
					m.ecsSelected[2] = 0
				}
				return nil
			}
		}
		return m.loadECSTasksCmd(cluster, service)
	}
	return nil
}

func (m model) ecsCurrentListLength() int {
	switch m.ecsLevel {
	case 0:
		return len(m.ecsClusters)
	case 1:
		if c := m.ecsCurrentClusterName(); c != "" {
			return len(m.ecsServices[c])
		}
	case 2:
		if c := m.ecsCurrentClusterName(); c != "" {
			if s := m.ecsCurrentServiceName(); s != "" {
				if taskMap, ok := m.ecsTasks[c]; ok {
					return len(taskMap[s])
				}
			}
		}
	}
	return 0
}

func (m model) ecsCurrentClusterName() string {
	if len(m.ecsClusters) == 0 || m.ecsSelected[0] >= len(m.ecsClusters) || m.ecsSelected[0] < 0 {
		return ""
	}
	return m.ecsClusters[m.ecsSelected[0]].Name
}

func (m model) ecsCurrentServiceName() string {
	cluster := m.ecsCurrentClusterName()
	if cluster == "" {
		return ""
	}
	services := m.ecsServices[cluster]
	if len(services) == 0 || m.ecsSelected[1] >= len(services) || m.ecsSelected[1] < 0 {
		return ""
	}
	return services[m.ecsSelected[1]].Name
}

func (m model) ecsCurrentTask() *awsapp.ECSTask {
	cluster := m.ecsCurrentClusterName()
	service := m.ecsCurrentServiceName()
	if cluster == "" || service == "" || m.ecsTasks[cluster] == nil {
		return nil
	}
	tasks := m.ecsTasks[cluster][service]
	if len(tasks) == 0 || m.ecsSelected[2] < 0 || m.ecsSelected[2] >= len(tasks) {
		return nil
	}
	return &tasks[m.ecsSelected[2]]
}

func (m model) ecsCurrentTaskArn() string {
	if t := m.ecsCurrentTask(); t != nil {
		return t.Arn
	}
	return ""
}

// ecsLogsMove scrolls the logs overlay, clamped to the flattened row range.
func (m *model) ecsLogsMove(delta int) {
	n := len(m.ecsLogRows())
	if n == 0 {
		return
	}
	s := m.ecsLogsScroll + delta
	if s < 0 {
		s = 0
	}
	if s >= n {
		s = n - 1
	}
	m.ecsLogsScroll = s
}

// ecsLogRows flattens log streams into display rows: a header per stream, then timestamped lines.
func (m model) ecsLogRows() []listRow {
	var rows []listRow
	for _, s := range m.ecsLogs {
		rows = append(rows, listRow{ID: s.LogStream, Label: s.Container + " " + s.LogGroup + "/" + s.LogStream})
		for _, ev := range s.Events {
			rows = append(rows, listRow{Label: ev.Timestamp.Format("15:04:05") + " " + ev.Message})
		}
	}
	return rows
}

func (m model) renderECSLogsView(width int) string {
	title := "Task logs"
	if t := m.ecsCurrentTask(); t != nil {
		title += ": " + t.ID
	}
	lines := []string{listHeader(title)}
	if m.ecsErr != nil {
		lines = append(lines, renderErrorLine(m.ecsErr))
	}
	if m.ecsLoading && len(m.ecsLogs) == 0 {
		lines = append(lines, listItem("Loading…"))
	} else if len(m.ecsLogs) == 0 {
		if m.ecsErr == nil {
			lines = append(lines, listItem("No logs found"))
		}
	} else {
		lines = append(lines, renderListWindow(m.ecsLogRows(), m.ecsLogsScroll, m.listHeight())...)
	}
	return lipgloss.JoinVertical(
		lipgloss.Left,
		list.Width(width).Render(lipgloss.JoinVertical(lipgloss.Left, lines...)),
		base.MarginTop(1).Width(width).Render(m.helpFor(tabECS)),
	)
}

func (m model) renderECSView() string {
	contentWidth := layoutWidth
	if m.width > 0 {
		contentWidth = m.width
	}

	if m.ecsShowLogs {
		return m.renderECSLogsView(contentWidth)
	}

	if m.clientErr != nil {
		lines := []string{listHeader("ECS Clusters"), renderErrorLine(m.clientErr)}
		return list.Width(contentWidth).Render(lipgloss.JoinVertical(lipgloss.Left, lines...))
	}

	var sections []string

	// One height budget for the whole frame: when a detail section renders,
	// the clusters window shrinks and the detail content gets the remainder
	// minus the detail tab bar chrome, so the ECS frame never exceeds the
	// flat-tab frame height.
	total := m.listHeight()
	cluster := m.ecsCurrentClusterName()
	clustersWindow := total
	if cluster != "" {
		clustersWindow = max(3, total/4)
	}

	// Clusters
	clLines := []string{listHeader("ECS Clusters")}
	if m.ecsErr != nil {
		clLines = append(clLines, renderErrorLine(m.ecsErr))
	}
	if m.ecsLoading && len(m.ecsClusters) == 0 {
		clLines = append(clLines, listItem("Loading…"))
	} else if len(m.ecsClusters) == 0 {
		if m.ecsErr == nil {
			clLines = append(clLines, listItem("No ECS clusters found"))
		}
	} else {
		rows := make([]listRow, len(m.ecsClusters))
		for i, cl := range m.ecsClusters {
			rows[i] = listRow{
				ID:    cl.Name,
				Label: fmt.Sprintf("%s (%s) services:%d running:%d", cl.Name, cl.Status, cl.ActiveServicesCount, cl.RunningTasksCount),
			}
		}
		clLines = append(clLines, renderListWindow(rows, m.ecsSelected[0], clustersWindow)...)
	}
	sections = append(sections, list.Width(contentWidth).Render(lipgloss.JoinVertical(lipgloss.Left, clLines...)))

	if cluster != "" {
		details := m.ecsDetails[cluster]
		services := m.ecsServices[cluster]

		detailTabs := TabBar{Labels: ecsDetailTabs, Active: m.ecsDetailTab}.Render(contentWidth)
		// The rendered tab bar is 3 lines of fixed chrome the detail section adds.
		detailHeight := max(1, total-clustersWindow-3)
		sections = append(sections, detailTabs)
		sections = append(sections, m.renderECSDetailContent(contentWidth, detailHeight, services, details))
	}

	info := m.helpFor(tabECS)
	return lipgloss.JoinVertical(lipgloss.Left, append(sections, base.MarginTop(1).Width(contentWidth).Render(info))...)
}

// The loadECS*Cmd constructors use pointer receivers so the ecsLoading flip persists, and capture gen/client/clientErr locally so the returned closure never touches the model from its goroutine.
func (m *model) loadECSClustersCmd() tea.Cmd {
	m.ecsLoading = true
	gen, client, clientErr := m.loadGen, m.client, m.clientErr
	return func() tea.Msg {
		if clientErr != nil {
			return ecsClustersLoadedMsg{gen: gen, err: clientErr}
		}
		if client == nil {
			return ecsClustersLoadedMsg{gen: gen, err: fmt.Errorf("AWS client not initialized")}
		}
		timeoutCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		clusters, err := client.ListECSClusters(timeoutCtx)
		return ecsClustersLoadedMsg{gen: gen, clusters: clusters, err: err}
	}
}

func (m *model) loadECSServicesCmd(cluster string) tea.Cmd {
	m.ecsLoading = true
	gen, client, clientErr := m.loadGen, m.client, m.clientErr
	return func() tea.Msg {
		if clientErr != nil {
			return ecsServicesLoadedMsg{gen: gen, cluster: cluster, err: clientErr}
		}
		if client == nil {
			return ecsServicesLoadedMsg{gen: gen, cluster: cluster, err: fmt.Errorf("AWS client not initialized")}
		}
		timeoutCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		services, err := client.ListECSServices(timeoutCtx, cluster)
		return ecsServicesLoadedMsg{gen: gen, cluster: cluster, services: services, err: err}
	}
}

func (m *model) loadECSTasksCmd(cluster, service string) tea.Cmd {
	m.ecsLoading = true
	gen, client, clientErr := m.loadGen, m.client, m.clientErr
	return func() tea.Msg {
		if clientErr != nil {
			return ecsTasksLoadedMsg{gen: gen, cluster: cluster, service: service, err: clientErr}
		}
		if client == nil {
			return ecsTasksLoadedMsg{gen: gen, cluster: cluster, service: service, err: fmt.Errorf("AWS client not initialized")}
		}
		timeoutCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		tasks, err := client.ListECSTasks(timeoutCtx, cluster, service)
		return ecsTasksLoadedMsg{gen: gen, cluster: cluster, service: service, tasks: tasks, err: err}
	}
}

func (m *model) loadECSDetailsCmd(cluster string) tea.Cmd {
	m.ecsLoading = true
	gen, client, clientErr := m.loadGen, m.client, m.clientErr
	return func() tea.Msg {
		if clientErr != nil {
			return ecsDetailsLoadedMsg{gen: gen, cluster: cluster, err: clientErr}
		}
		if client == nil {
			return ecsDetailsLoadedMsg{gen: gen, cluster: cluster, err: fmt.Errorf("AWS client not initialized")}
		}
		timeoutCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		data, err := client.LoadECSClusterData(timeoutCtx, cluster)
		return ecsDetailsLoadedMsg{gen: gen, cluster: cluster, data: data, err: err}
	}
}

func (m *model) loadECSTaskLogsCmd(cluster, taskArn string) tea.Cmd {
	m.ecsLoading = true
	gen, client, clientErr := m.loadGen, m.client, m.clientErr
	return func() tea.Msg {
		if clientErr != nil {
			return ecsLogsLoadedMsg{gen: gen, taskArn: taskArn, err: clientErr}
		}
		if client == nil {
			return ecsLogsLoadedMsg{gen: gen, taskArn: taskArn, err: fmt.Errorf("AWS client not initialized")}
		}
		timeoutCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		streams, err := client.GetECSTaskLogs(timeoutCtx, cluster, taskArn, 100)
		return ecsLogsLoadedMsg{gen: gen, taskArn: taskArn, streams: streams, err: err}
	}
}

// loadSecretDetailCmd opens the Secrets detail pane and fetches the secret metadata by its listRow ID; the value stays unfetched until reveal.
func (m *model) loadSecretDetailCmd(id string) tea.Cmd {
	m.detailTab = tabSecrets
	m.detailID = id
	m.detailLines = nil
	m.detailRaw = ""
	m.detailErr = nil
	m.detailLoading = true
	m.detailReveal = false
	m.detailValueLoaded = false
	m.detailValueLoading = false
	m.detailValueErr = nil
	gen, client, clientErr := m.loadGen, m.client, m.clientErr
	return func() tea.Msg {
		if clientErr != nil {
			return resourceDetailMsg{gen: gen, tab: tabSecrets, id: id, err: clientErr}
		}
		if client == nil {
			return resourceDetailMsg{gen: gen, tab: tabSecrets, id: id, err: fmt.Errorf("AWS client not initialized")}
		}
		timeoutCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		details, err := client.GetSecretDetails(timeoutCtx, id)
		if err != nil {
			return resourceDetailMsg{gen: gen, tab: tabSecrets, id: id, err: err}
		}
		return resourceDetailMsg{gen: gen, tab: tabSecrets, id: id, lines: formatSecretDetail(details)}
	}
}

// loadSecretValueCmd fetches the secret plaintext on first reveal, preferring the pretty JSON rendering.
func (m *model) loadSecretValueCmd(id string) tea.Cmd {
	m.detailValueLoading = true
	m.detailValueErr = nil
	gen, client, clientErr := m.loadGen, m.client, m.clientErr
	return func() tea.Msg {
		if clientErr != nil {
			return secretValueLoadedMsg{gen: gen, id: id, err: clientErr}
		}
		if client == nil {
			return secretValueLoadedMsg{gen: gen, id: id, err: fmt.Errorf("AWS client not initialized")}
		}
		timeoutCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		value, prettyJSON, err := client.GetSecretValueString(timeoutCtx, id)
		if err != nil {
			return secretValueLoadedMsg{gen: gen, id: id, err: err}
		}
		if prettyJSON != "" {
			value = prettyJSON
		}
		return secretValueLoadedMsg{gen: gen, id: id, value: value}
	}
}

var ecsDetailTabs = []string{
	"Services",
	"Tasks",
	"Tags",
}

// renderECSDetailContent renders the active detail tab windowed to at most height terminal lines.
func (m model) renderECSDetailContent(width, height int, services []awsapp.ECSService, details *awsapp.ECSClusterData) string {
	// Lists inside the detail get a slice of the budget; the info block below fills the rest until the height cut.
	windowH := max(3, height/3)
	var lines []string
	switch ecsDetailTabs[m.ecsDetailTab] {
	case "Services":
		lines = []string{listHeader("Services")}
		if len(services) == 0 {
			lines = append(lines, listItem("No services"))
		} else {
			rows := make([]listRow, len(services))
			for i, svc := range services {
				rows[i] = listRow{
					ID:    svc.Name,
					Label: fmt.Sprintf("%s (%s) desired:%d running:%d", svc.Name, svc.Status, svc.DesiredCount, svc.RunningCount),
				}
			}
			cursor := -1
			if m.ecsLevel >= 1 {
				cursor = m.ecsSelected[1]
			}
			lines = append(lines, renderListWindow(rows, cursor, windowH)...)
			if sel := m.ecsCurrentServiceName(); sel != "" {
				var svc *awsapp.ECSService
				for i := range services {
					if services[i].Name == sel {
						svc = &services[i]
						break
					}
				}
				if svc != nil {
					lines = append(lines, "")
					lines = append(lines, listHeader("Service information"))
					lines = append(lines, listItem(fmt.Sprintf("Name: %s", svc.Name)))
					if svc.Arn != "" {
						lines = append(lines, listItem("ARN: "+svc.Arn))
					}
					var scopeParts []string
					if svc.Cluster != "" {
						scopeParts = append(scopeParts, svc.Cluster)
					}
					if svc.Region != "" {
						scopeParts = append(scopeParts, svc.Region)
					}
					if len(scopeParts) > 0 {
						lines = append(lines, listItem("Scope: "+strings.Join(scopeParts, " | ")))
					}
					lines = append(lines, listItem(fmt.Sprintf("Status: %s | Launch: %s", svc.Status, svc.LaunchType)))
					if svc.CreatedAt != nil {
						lines = append(lines, listItem("Created: "+svc.CreatedAt.Format("2006-01-02 15:04 (MST)")))
					}
					lines = append(lines, listItem("Task Definition: "+svc.TaskDefinition))

					lines = append(lines, "")
					lines = append(lines, listHeader("Current deployment"))
					if len(svc.Deployments) > 0 {
						dep := svc.Deployments[0]
						lines = append(lines, listItem(fmt.Sprintf("Status: %s", dep.Status)))
						lines = append(lines, listItem(fmt.Sprintf("Desired/Running/Pending: %d/%d/%d", dep.Desired, dep.Running, dep.Pending)))
						if dep.Created != nil {
							lines = append(lines, listItem("Created: "+dep.Created.Format("2006-01-02 15:04:05")))
						}
					} else {
						lines = append(lines, listItem("No deployment details available"))
					}
					if svc.HealthCheckGracePeriodSecs > 0 {
						lines = append(lines, listItem(fmt.Sprintf("Health check grace: %ds", svc.HealthCheckGracePeriodSecs)))
					}

					lines = append(lines, "")
					lines = append(lines, listHeader("Health status"))
					overall := "Unknown"
					switch {
					case svc.DesiredCount == 0:
						overall = "Idle (0 desired)"
					case svc.RunningCount == svc.DesiredCount && svc.PendingCount == 0:
						overall = "Healthy"
					default:
						overall = fmt.Sprintf("Degraded (%d/%d running, %d pending)", svc.RunningCount, svc.DesiredCount, svc.PendingCount)
					}
					lines = append(lines, listItem(overall))

					lines = append(lines, "")
					lines = append(lines, listHeader("Load balancer"))
					if len(svc.LoadBalancers) == 0 {
						lines = append(lines, listItem("No load balancer configured"))
					} else {
						for _, lb := range svc.LoadBalancers {
							lines = append(lines, listItem(fmt.Sprintf("- %s (%s)", lb.Name, lb.Type)))
							if lb.ContainerMapping != "" {
								lines = append(lines, listItem("  Container: "+lb.ContainerMapping))
							}
							if lb.Listener != "" {
								lines = append(lines, listItem("  Listener: "+lb.Listener))
							}
							if lb.TargetGroup != "" {
								lines = append(lines, listItem("  Target group: "+lb.TargetGroup))
							}
						}
					}

					if len(svc.Events) > 0 {
						lines = append(lines, "")
						lines = append(lines, listHeader("Recent events"))
						for _, ev := range svc.Events {
							msg := ev.Message
							if ev.When != nil {
								msg = fmt.Sprintf("%s (%s)", msg, ev.When.Format("2006-01-02 15:04:05"))
							}
							lines = append(lines, listItem("  - "+msg))
						}
					}

					lines = append(lines, "")
					lines = append(lines, listHeader("Quick access"))
					if svc.ConsoleURL != "" {
						lines = append(lines, listItem("Console: "+svc.ConsoleURL))
					} else {
						lines = append(lines, listItem("Console URL not available"))
					}
				}
			}
		}
	case "Tasks":
		lines = []string{listHeader("Tasks")}
		// Tasks always reflect the selected service.
		var taskList []awsapp.ECSTask
		if svc := m.ecsCurrentServiceName(); svc != "" {
			if m.ecsTasks[m.ecsCurrentClusterName()] != nil {
				taskList = m.ecsTasks[m.ecsCurrentClusterName()][svc]
			}
		}
		if len(taskList) == 0 {
			lines = append(lines, listItem("No tasks"))
		} else {
			rows := make([]listRow, len(taskList))
			for i, task := range taskList {
				rows[i] = listRow{
					ID:    task.ID,
					Label: fmt.Sprintf("%s (%s) %s/%s", task.ID, task.Status, task.CPU, task.Memory),
				}
			}
			cursor := -1
			if m.ecsLevel >= 2 {
				cursor = m.ecsSelected[2]
			}
			lines = append(lines, renderListWindow(rows, cursor, windowH)...)
			// Details for selected task
			selectedIdx := m.ecsSelected[2]
			if selectedIdx >= 0 && selectedIdx < len(taskList) {
				task := taskList[selectedIdx]
				lines = append(lines, "")
				lines = append(lines, listHeader("Containers"))
				if len(task.Containers) == 0 {
					lines = append(lines, listItem("No containers"))
				} else {
					for i, c := range task.Containers {
						mem := formatMemoryLimits(c.MemoryHardMB, c.MemorySoftMB)
						cpu := "-"
						if c.CPU > 0 {
							cpu = fmt.Sprintf("%.3f", c.CPU)
						}
						row := fmt.Sprintf("%d) %s | runtime:%s | image:%s | digest:%s | status:%s | health:%s | cpu:%s | mem:%s",
							i+1,
							c.Name,
							truncateMiddle(c.RuntimeID, 24),
							truncateMiddle(c.ImageURI, 48),
							truncateMiddle(c.ImageDigest, 32),
							c.LastStatus,
							c.HealthStatus,
							cpu,
							mem,
						)
						lines = append(lines, listItem(row))
					}
				}
				if task.ConsoleURL != "" {
					lines = append(lines, listItem("Console: "+task.ConsoleURL))
				}

				lines = append(lines, "")
				lines = append(lines, listHeader("Configuration"))
				cfg := task.Config
				if cfg.CPU != "" || cfg.Memory != "" {
					lines = append(lines, listItem(fmt.Sprintf("CPU | Memory: %s | %s", cfg.CPU, cfg.Memory)))
				}
				if cfg.OperatingSystem != "" || cfg.Architecture != "" {
					lines = append(lines, listItem(fmt.Sprintf("OS/Arch: %s/%s", cfg.OperatingSystem, cfg.Architecture)))
				}
				if cfg.PlatformVersion != "" {
					lines = append(lines, listItem("Platform version: "+cfg.PlatformVersion))
				}
				if cfg.TaskExecutionRole != "" {
					lines = append(lines, listItem("Task execution role: "+cfg.TaskExecutionRole))
				}
				if cfg.TaskRole != "" {
					lines = append(lines, listItem("Task role: "+cfg.TaskRole))
				}
				if cfg.ECSExec != "" {
					lines = append(lines, listItem("ECS Exec: "+cfg.ECSExec))
				}
				if cfg.CapacityProvider != "" {
					lines = append(lines, listItem("Capacity provider: "+cfg.CapacityProvider))
				}
				if cfg.LaunchType != "" {
					lines = append(lines, listItem("Launch type: "+cfg.LaunchType))
				}
				if cfg.TaskDefinition != "" {
					lines = append(lines, listItem("Task definition: "+cfg.TaskDefinition))
				}
				if cfg.TaskGroup != "" {
					lines = append(lines, listItem("Task group: "+cfg.TaskGroup))
				}
				if cfg.ServiceName != "" {
					lines = append(lines, listItem("Service: "+cfg.ServiceName))
				}
				if cfg.NetworkMode != "" {
					lines = append(lines, listItem("Network mode: "+cfg.NetworkMode))
				}
				if cfg.ENIID != "" {
					lines = append(lines, listItem("ENI ID: "+cfg.ENIID))
				}
				if cfg.SubnetID != "" {
					lines = append(lines, listItem("Subnet: "+cfg.SubnetID))
				}
				if cfg.PrivateIP != "" || cfg.PublicIP != "" {
					lines = append(lines, listItem(fmt.Sprintf("IP: %s (public: %s)", cfg.PrivateIP, emptyDash(cfg.PublicIP))))
				}
				if cfg.MACAddress != "" {
					lines = append(lines, listItem("MAC: "+cfg.MACAddress))
				}
			}
		}
	case "Tags":
		lines = []string{listHeader("Tags")}
		if details == nil || len(details.Tags) == 0 {
			lines = append(lines, listItem("No tags"))
		} else {
			for k, v := range details.Tags {
				lines = append(lines, listItem(fmt.Sprintf("%s: %s", k, v)))
			}
		}
	}
	content := truncateHeight(lipgloss.JoinVertical(lipgloss.Left, lines...), height)
	return list.Width(width).Render(content)
}

// truncateHeight cuts a rendered block to at most n terminal lines.
func truncateHeight(s string, n int) string {
	if n <= 0 {
		return ""
	}
	parts := strings.Split(s, "\n")
	if len(parts) <= n {
		return s
	}
	return strings.Join(parts[:n], "\n")
}

func formatMemoryLimits(hardMB, softMB int32) string {
	format := func(v int32) string {
		if v <= 0 {
			return "-"
		}
		return fmt.Sprintf("%.3f GB", float64(v)/1024.0)
	}
	return fmt.Sprintf("%s / %s", format(hardMB), format(softMB))
}

func truncateMiddle(s string, maxLen int) string {
	if maxLen <= 0 || len(s) <= maxLen {
		return s
	}
	if maxLen <= 3 {
		return s[:maxLen]
	}
	prefix := (maxLen - 3) / 2
	suffix := maxLen - 3 - prefix
	return s[:prefix] + "..." + s[len(s)-suffix:]
}

func emptyDash(v string) string {
	if strings.TrimSpace(v) == "" {
		return "-"
	}
	return v
}
