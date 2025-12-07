package ui

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	awsapp "github.com/noelruault/lazyawschic/apps/aws"
	"github.com/noelruault/lazyawschic/config"
)

type appTab string

const (
	tabAccounts appTab = "Accounts"
	tabDemo     appTab = "Demo"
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
	loader func(context.Context, *awsapp.Client) ([]string, error)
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
	items  []string
	err    error
	loaded bool
}

type serviceDataMsg struct {
	result serviceResult
}

type profileSwitchedMsg struct {
	client  *awsapp.Client
	profile string
	err     error
}

type ecsClustersLoadedMsg struct {
	clusters []awsapp.ECSCluster
	err      error
}

type ecsServicesLoadedMsg struct {
	cluster  string
	services []awsapp.ECSService
	err      error
}

type ecsTasksLoadedMsg struct {
	cluster string
	service string
	tasks   []awsapp.ECSTask
	err     error
}

type ecsDetailsLoadedMsg struct {
	cluster string
	data    *awsapp.ECSClusterData
	err     error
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
	helpText        string

	ecsClusters        []awsapp.ECSCluster
	ecsServices        map[string][]awsapp.ECSService
	ecsTasks           map[string]map[string][]awsapp.ECSTask
	ecsDetails         map[string]*awsapp.ECSClusterData
	ecsLevel           int   // 0=clusters,1=services,2=tasks
	ecsSelected        []int // per level
	ecsLoading         bool
	ecsErr             error
	ecsSelectedCluster string
	ecsDetailTab       int

	services map[appTab]serviceResult
	loading  map[appTab]bool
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
		tabs:            []appTab{tabAccounts, tabECS, tabECR, tabEKS, tabEC2, tabS3, tabSecrets, tabDemo},
		services:        make(map[appTab]serviceResult),
		loading:         make(map[appTab]bool),
		client:          client,
		clientErr:       clientErr,
		appCfg:          cfg,
		currentProfile:  os.Getenv("AWS_PROFILE"),
		selectedProfile: 0,
		helpText:        defaultHelpText(),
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
		switch msg.Type {
		case tea.KeyCtrlC:
			return m, tea.Quit
		case tea.KeyUp:
			if m.tabs[m.activeIdx] == tabAccounts && len(m.profiles) > 0 {
				m.selectedProfile--
				if m.selectedProfile < 0 {
					m.selectedProfile = len(m.profiles) - 1
				}
				return m, nil
			}
			if m.tabs[m.activeIdx] == tabECS {
				m.ecsMove(-1)
				return m, nil
			}
		case tea.KeyDown:
			if m.tabs[m.activeIdx] == tabAccounts && len(m.profiles) > 0 {
				m.selectedProfile++
				if m.selectedProfile >= len(m.profiles) {
					m.selectedProfile = 0
				}
				return m, nil
			}
			if m.tabs[m.activeIdx] == tabECS {
				m.ecsMove(1)
				return m, nil
			}
		case tea.KeyRight, tea.KeyCtrlF:
			m.activeIdx = (m.activeIdx + 1) % len(m.tabs)
			return m, m.ensureLoaded(m.tabs[m.activeIdx])
		case tea.KeyLeft, tea.KeyCtrlB:
			if m.tabs[m.activeIdx] == tabECS && m.ecsLevel > 0 {
				m.ecsLevel--
				return m, nil
			}
			m.activeIdx = (m.activeIdx - 1 + len(m.tabs)) % len(m.tabs)
			return m, m.ensureLoaded(m.tabs[m.activeIdx])
		case tea.KeyTab:
			if m.tabs[m.activeIdx] == tabECS {
				m.shiftECSDetailTab(1)
				return m, nil
			}
		case tea.KeyShiftTab:
			if m.tabs[m.activeIdx] == tabECS {
				m.shiftECSDetailTab(-1)
				return m, nil
			}
		case tea.KeyBackspace:
			if m.tabs[m.activeIdx] == tabECS && m.ecsLevel > 0 {
				m.ecsLevel--
				return m, nil
			}
		default:
			// number shortcuts 1..n
			switch msg.String() {
			case "1", "2", "3", "4", "5", "6", "7", "8":
				n := int(msg.String()[0] - '1')
				if n >= 0 && n < len(m.tabs) {
					m.activeIdx = n
					return m, m.ensureLoaded(m.tabs[m.activeIdx])
				}
			}

			// Account-specific navigation
			if m.tabs[m.activeIdx] == tabAccounts {
				switch msg.String() {
				case "up", "k":
					if len(m.profiles) > 0 {
						m.selectedProfile--
						if m.selectedProfile < 0 {
							m.selectedProfile = len(m.profiles) - 1
						}
					}
				case "down", "j":
					if len(m.profiles) > 0 {
						m.selectedProfile++
						if m.selectedProfile >= len(m.profiles) {
							m.selectedProfile = 0
						}
					}
				case "enter":
					if len(m.profiles) > 0 && m.selectedProfile >= 0 && m.selectedProfile < len(m.profiles) {
						return m, m.switchProfileCmd(m.profiles[m.selectedProfile])
					}
				}
			}
			// ECS navigation
			if m.tabs[m.activeIdx] == tabECS {
				switch msg.String() {
				case "up", "k":
					m.ecsMove(-1)
				case "down", "j":
					m.ecsMove(1)
				case "enter":
					return m, m.ecsEnter()
				case "left", "h":
					if m.ecsLevel > 0 {
						m.ecsLevel--
						return m, nil
					}
				}
			}
		}
	case serviceDataMsg:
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
		// Reset data caches so other tabs reload under the new profile.
		m.services = make(map[appTab]serviceResult)
		m.loading = make(map[appTab]bool)
		m.ecsClusters = nil
		m.ecsServices = map[string][]awsapp.ECSService{}
		m.ecsTasks = map[string]map[string][]awsapp.ECSTask{}
		m.ecsLevel = 0
		m.ecsSelected = []int{0, 0, 0}
		// Reload accounts after switching.
		return m, m.ensureLoaded(tabAccounts)
	case ecsClustersLoadedMsg:
		m.ecsLoading = false
		m.ecsErr = msg.err
		if msg.err == nil {
			m.ecsClusters = msg.clusters
			m.ecsSelected[0] = 0
		}
	case ecsServicesLoadedMsg:
		m.ecsLoading = false
		if m.ecsServices == nil {
			m.ecsServices = map[string][]awsapp.ECSService{}
		}
		m.ecsErr = msg.err
		if msg.err == nil {
			m.ecsServices[msg.cluster] = msg.services
			m.ecsSelected[1] = 0
			m.ecsLevel = 1
		}
	case ecsTasksLoadedMsg:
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
			m.ecsSelected[2] = 0
			m.ecsLevel = 2
		}
	case ecsDetailsLoadedMsg:
		m.ecsLoading = false
		m.ecsErr = msg.err
		if msg.err == nil {
			if m.ecsDetails == nil {
				m.ecsDetails = map[string]*awsapp.ECSClusterData{}
			}
			m.ecsDetails[msg.cluster] = msg.data
			m.ecsSelectedCluster = msg.cluster
		}
	}

	return m, nil
}

func (m model) ensureLoaded(t appTab) tea.Cmd {
	if t == tabDemo {
		return nil
	}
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

func (m model) loadServiceCmd(svc serviceLoader) tea.Cmd {
	if svc.loader == nil {
		return nil
	}
	m.loading[svc.tab] = true
	return func() tea.Msg {
		timeoutCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		res := serviceResult{
			tab:   svc.tab,
			label: svc.label,
		}
		if m.clientErr != nil {
			res.err = m.clientErr
		} else if m.client == nil {
			res.err = fmt.Errorf("AWS client not initialized")
		} else {
			res.items, res.err = svc.loader(timeoutCtx, m.client)
		}
		return serviceDataMsg{result: res}
	}
}

func (m model) switchProfileCmd(profile string) tea.Cmd {
	return func() tea.Msg {
		timeoutCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		client, err := awsapp.NewClientWithProfile(timeoutCtx, profile)
		return profileSwitchedMsg{
			client:  client,
			profile: profile,
			err:     err,
		}
	}
}

func (m model) View() string {
	var doc strings.Builder
	doc.WriteString(renderTabsView(m) + "\n\n")

	active := m.tabs[m.activeIdx]
	switch active {
	case tabDemo:
		doc.WriteString(renderDemo(m.width))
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

func defaultHelpText() string {
	return "Use ←/→ or 1-8 to switch tabs. ↑/↓ move up/down, Enter to select. Ctrl+C to quit."
}

// ECS helpers and view
func (m *model) shiftECSDetailTab(delta int) {
	tabs := len(ecsDetailTabs)
	if tabs == 0 {
		return
	}
	m.ecsDetailTab = (m.ecsDetailTab + delta + tabs) % tabs
}

func (m model) ecsMove(delta int) {
	listLen := m.ecsCurrentListLength()
	if listLen == 0 {
		return
	}
	level := m.ecsLevel
	m.ecsSelected[level] = (m.ecsSelected[level] + delta + listLen) % listLen
}

func (m model) ecsEnter() tea.Cmd {
	if m.ecsLevel == 0 {
		cluster := m.ecsCurrentClusterName()
		if cluster == "" {
			return nil
		}
		if _, ok := m.ecsServices[cluster]; ok {
			m.ecsLevel = 1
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
			if _, exists := taskMap[service]; exists {
				m.ecsLevel = 2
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

func (m model) renderECSView() string {
	contentWidth := layoutWidth
	if m.width > 0 {
		contentWidth = m.width
	}

	var sections []string

	// Clusters
	clLines := []string{listHeader("ECS Clusters")}
	if m.ecsLoading && len(m.ecsClusters) == 0 {
		clLines = append(clLines, listItem("Loading…"))
	} else if m.ecsErr != nil && len(m.ecsClusters) == 0 {
		clLines = append(clLines, listItem("error: "+m.ecsErr.Error()))
	} else if len(m.ecsClusters) == 0 {
		clLines = append(clLines, listItem("No ECS clusters found"))
	} else {
		for i, cl := range m.ecsClusters {
			prefix := "  "
			if i == m.ecsSelected[0] {
				prefix = "→ "
			}
			desc := fmt.Sprintf("%s%s (%s) services:%d running:%d", prefix, cl.Name, cl.Status, cl.ActiveServicesCount, cl.RunningTasksCount)
			clLines = append(clLines, listItem(desc))
		}
	}
	sections = append(sections, list.Width(contentWidth).Render(lipgloss.JoinVertical(lipgloss.Left, clLines...)))

	if cluster := m.ecsCurrentClusterName(); cluster != "" {
		details := m.ecsDetails[cluster]
		services := m.ecsServices[cluster]

		sections = append(sections, m.renderECSDetailTabs(contentWidth))
		sections = append(sections, m.renderECSDetailContent(contentWidth, services, details))
	}

	info := "ECS: ↑/↓ move, Enter drill, ←/Backspace up."
	return lipgloss.JoinVertical(lipgloss.Left, append(sections, base.MarginTop(1).Width(contentWidth).Render(info))...)
}

func (m model) loadECSClustersCmd() tea.Cmd {
	m.ecsLoading = true
	return func() tea.Msg {
		timeoutCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		clusters, err := m.client.ListECSClusters(timeoutCtx)
		return ecsClustersLoadedMsg{clusters: clusters, err: err}
	}
}

func (m model) loadECSServicesCmd(cluster string) tea.Cmd {
	m.ecsLoading = true
	return func() tea.Msg {
		timeoutCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		services, err := m.client.ListECSServices(timeoutCtx, cluster)
		return ecsServicesLoadedMsg{cluster: cluster, services: services, err: err}
	}
}

func (m model) loadECSTasksCmd(cluster, service string) tea.Cmd {
	m.ecsLoading = true
	return func() tea.Msg {
		timeoutCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		tasks, err := m.client.ListECSTasks(timeoutCtx, cluster, service)
		return ecsTasksLoadedMsg{cluster: cluster, service: service, tasks: tasks, err: err}
	}
}

func (m model) loadECSDetailsCmd(cluster string) tea.Cmd {
	m.ecsLoading = true
	return func() tea.Msg {
		timeoutCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		data, err := m.client.LoadECSClusterData(timeoutCtx, cluster)
		return ecsDetailsLoadedMsg{cluster: cluster, data: data, err: err}
	}
}

func renderSimpleList(width int, title string, items []string) string {
	lines := []string{listHeader(title)}
	if len(items) == 0 {
		lines = append(lines, listItem("No data"))
	} else {
		for _, v := range items {
			lines = append(lines, listItem(v))
		}
	}
	return list.Width(width).Render(lipgloss.JoinVertical(lipgloss.Left, lines...))
}

var ecsDetailTabs = []string{
	"Services",
	"Tasks",
	"Infrastructure",
	"Metrics",
	"Scheduled tasks",
	"Configuration",
	"Event history",
	"Tags",
}

func (m model) renderECSDetailTabs(width int) string {
	var rendered []string
	for i, name := range ecsDetailTabs {
		if i == m.ecsDetailTab {
			rendered = append(rendered, activeTab.Render(name))
		} else {
			rendered = append(rendered, tab.Render(name))
		}
	}
	row := lipgloss.JoinHorizontal(lipgloss.Top, rendered...)
	return lipgloss.JoinHorizontal(lipgloss.Bottom, row, tabGap.Render(strings.Repeat(" ", max(0, width-lipgloss.Width(row)-2))))
}

func (m model) renderECSDetailContent(width int, services []awsapp.ECSService, details *awsapp.ECSClusterData) string {
	switch ecsDetailTabs[m.ecsDetailTab] {
	case "Services":
		lines := []string{listHeader("Services")}
		if len(services) == 0 {
			lines = append(lines, listItem("No services"))
		} else {
			for i, svc := range services {
				prefix := "  "
				if i == m.ecsSelected[1] && m.ecsLevel >= 1 {
					prefix = "→ "
				}
				desc := fmt.Sprintf("%s%s (%s) desired:%d running:%d", prefix, svc.Name, svc.Status, svc.DesiredCount, svc.RunningCount)
				lines = append(lines, listItem(desc))
			}
		}
		return list.Width(width).Render(lipgloss.JoinVertical(lipgloss.Left, lines...))
	case "Tasks":
		lines := []string{listHeader("Tasks")}
		var taskList []awsapp.ECSTask
		if details != nil && len(details.Tasks) > 0 {
			taskList = details.Tasks
		} else if svc := m.ecsCurrentServiceName(); svc != "" {
			if m.ecsTasks[m.ecsCurrentClusterName()] != nil {
				taskList = m.ecsTasks[m.ecsCurrentClusterName()][svc]
			}
		}
		if len(taskList) == 0 {
			lines = append(lines, listItem("No tasks"))
		} else {
			for i, task := range taskList {
				prefix := "  "
				if i == m.ecsSelected[2] && m.ecsLevel >= 2 {
					prefix = "→ "
				}
				desc := fmt.Sprintf("%s%s (%s) %s/%s", prefix, task.ID, task.Status, task.CPU, task.Memory)
				lines = append(lines, listItem(desc))
			}
		}
		return list.Width(width).Render(lipgloss.JoinVertical(lipgloss.Left, lines...))
	case "Infrastructure":
		items := []string{"No data"}
		if details != nil && len(details.Infrastructure) > 0 {
			items = details.Infrastructure
		}
		return renderSimpleList(width, "Infrastructure", items)
	case "Metrics":
		items := []string{"Metrics: not collected in this preview"}
		if details != nil && len(details.Metrics) > 0 {
			items = details.Metrics
		}
		return renderSimpleList(width, "Metrics", items)
	case "Scheduled tasks":
		items := []string{"Scheduled tasks: not collected in this preview"}
		if details != nil && len(details.Scheduled) > 0 {
			items = details.Scheduled
		}
		return renderSimpleList(width, "Scheduled tasks", items)
	case "Configuration":
		items := []string{"Configuration: not collected in this preview"}
		if details != nil && len(details.Configuration) > 0 {
			items = details.Configuration
		}
		return renderSimpleList(width, "Configuration", items)
	case "Event history":
		items := []string{"Event history: not collected in this preview"}
		if details != nil && len(details.EventHistory) > 0 {
			items = details.EventHistory
		}
		return renderSimpleList(width, "Event history", items)
	case "Tags":
		lines := []string{listHeader("Tags")}
		if details == nil || len(details.Tags) == 0 {
			lines = append(lines, listItem("No tags"))
		} else {
			for k, v := range details.Tags {
				lines = append(lines, listItem(fmt.Sprintf("%s: %s", k, v)))
			}
		}
		return list.Width(width).Render(lipgloss.JoinVertical(lipgloss.Left, lines...))
	}
	return ""
}
