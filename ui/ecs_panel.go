// ecs_panel.go — the ECS side panel. Unlike lazydocker's flat panels (containers,
// images, ...), ECS is a 3-level drill (contract §2.10): clusters -> services ->
// tasks, sharing one SideListPanel[*ecsRow] whose rows change shape with the level.
package ui

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/jesseduffield/gocui"

	"github.com/noelruault/lazyaws/apps/aws"
	"github.com/noelruault/lazyaws/ui/panels"
	"github.com/noelruault/lazyaws/ui/presentation"
	"github.com/noelruault/lazyaws/ui/tasks"
	"github.com/noelruault/lazyaws/ui/utils"
)

type ecsDrillLevel int

const (
	ecsLevelClusters ecsDrillLevel = iota
	ecsLevelServices
	ecsLevelTasks
)

// ecsDrillState is the ECS panel's drill position, kept on Gui (the panel type
// itself is the generic SideListPanel[T] shared with every other side panel).
type ecsDrillState struct {
	level   ecsDrillLevel
	cluster string // selected cluster name, set once level > clusters
	service string // selected service name, set once level == tasks
}

type ecsRowKind int

const (
	ecsRowKindCluster ecsRowKind = iota
	ecsRowKindService
	ecsRowKindTask
)

// ecsRow is one line in the ECS panel; exactly one of Cluster/Service/Task is set, per Kind.
type ecsRow struct {
	Kind    ecsRowKind
	Cluster *aws.ECSCluster
	Service *aws.ECSService
	Task    *aws.ECSTask
}

func (r *ecsRow) arn() string {
	switch r.Kind {
	case ecsRowKindService:
		return r.Service.Arn
	case ecsRowKindTask:
		return r.Task.Arn
	default:
		return r.Cluster.Arn
	}
}

func (r *ecsRow) name() string {
	switch r.Kind {
	case ecsRowKindService:
		return r.Service.Name
	case ecsRowKindTask:
		return r.Task.ID
	default:
		return r.Cluster.Name
	}
}

func (r *ecsRow) status() string {
	switch r.Kind {
	case ecsRowKindService:
		return r.Service.Status
	case ecsRowKindTask:
		return r.Task.Status
	default:
		return r.Cluster.Status
	}
}

func (gui *Gui) getECSPanel() *panels.SideListPanel[*ecsRow] {
	return &panels.SideListPanel[*ecsRow]{
		ContextState: &panels.ContextState[*ecsRow]{
			GetMainTabs: func() []panels.MainTab[*ecsRow] {
				return []panels.MainTab[*ecsRow]{
					{Key: "config", Title: "Config", Render: gui.renderECSConfig},
				}
			},
			GetItemContextCacheKey: func(row *ecsRow) string {
				return fmt.Sprintf("ecs-%d-%d-%s", gui.ecsDrill.level, row.Kind, row.arn())
			},
		},

		ListPanel: panels.ListPanel[*ecsRow]{
			List: panels.NewFilteredList[*ecsRow](),
			View: gui.Views.ECS,
		},
		NoItemsMessage: "no ECS resources found",
		Gui:            gui.intoInterface(),

		Sort: func(a, b *ecsRow) bool { return a.name() < b.name() },
		GetTableCells: func(row *ecsRow) []string {
			return []string{presentation.StatusCell(row.status(), presentation.StatusStyleIcon), row.name()}
		},
	}
}

// renderECSConfig is the MINIMAL Config tab: FormatMap of fields already fetched
// by the list load, no extra AWS calls. Full per-kind tabs (Deployments, Events,
// Logs, Tags) land in s3-ecs-panel-drillb.
func (gui *Gui) renderECSConfig(row *ecsRow) tasks.TaskFunc {
	return gui.NewSimpleRenderStringTask(func() string {
		switch row.Kind {
		case ecsRowKindCluster:
			c := row.Cluster
			return utils.FormatMap(0, map[string]string{
				"Name":                  c.Name,
				"Status":                c.Status,
				"Running tasks":         strconv.Itoa(int(c.RunningTasksCount)),
				"Pending tasks":         strconv.Itoa(int(c.PendingTasksCount)),
				"Active services":       strconv.Itoa(int(c.ActiveServicesCount)),
				"Registered containers": strconv.Itoa(int(c.RegisteredContainerCount)),
			})
		case ecsRowKindService:
			s := row.Service
			return utils.FormatMap(0, map[string]string{
				"Name":            s.Name,
				"Status":          s.Status,
				"Task definition": s.TaskDefinition,
				"Launch type":     s.LaunchType,
				"Desired":         strconv.Itoa(int(s.DesiredCount)),
				"Running":         strconv.Itoa(int(s.RunningCount)),
				"Pending":         strconv.Itoa(int(s.PendingCount)),
			})
		default: // task
			t := row.Task
			return utils.FormatMap(0, map[string]string{
				"ID":          t.ID,
				"Status":      t.Status,
				"Health":      t.Health,
				"Launch type": t.LaunchType,
				"CPU":         t.CPU,
				"Memory":      t.Memory,
			})
		}
	})
}

// ecsDrillDown computes the next drill state + panel title from the current
// state given the selected row's cluster/service name. Pure (no Gui) so it's
// unit-testable without a running gocui backend. Callers guard the
// ecsLevelTasks case themselves (enter at the deepest level focuses main instead).
func ecsDrillDown(state ecsDrillState, clusterName, serviceName string) (ecsDrillState, string) {
	switch state.level {
	case ecsLevelClusters:
		next := ecsDrillState{level: ecsLevelServices, cluster: clusterName}
		return next, "ECS: " + next.cluster
	case ecsLevelServices:
		next := ecsDrillState{level: ecsLevelTasks, cluster: state.cluster, service: serviceName}
		return next, "ECS: " + next.cluster + "/" + next.service
	default:
		return state, "ECS: " + state.cluster + "/" + state.service
	}
}

// ecsDrillUp computes the popped-one-level drill state + panel title. Callers
// guard the ecsLevelClusters case themselves (esc there falls through to the
// global escape handler instead).
func ecsDrillUp(state ecsDrillState) (ecsDrillState, string) {
	switch state.level {
	case ecsLevelTasks:
		next := ecsDrillState{level: ecsLevelServices, cluster: state.cluster}
		return next, "ECS: " + next.cluster
	case ecsLevelServices:
		return ecsDrillState{}, "ECS"
	default:
		return state, "ECS"
	}
}

// handleECSDrillDown is the "ecs" view's enter override (registered in
// keybindings.go ahead of the generic side-panel enter loop): drills one level
// deeper instead of focusing the main panel, except at the deepest level where
// it behaves like every other side panel.
func (gui *Gui) handleECSDrillDown(g *gocui.Gui, v *gocui.View) error {
	if gui.ecsDrill.level == ecsLevelTasks {
		return gui.handleEnterMain(g, v)
	}

	row, err := gui.Panels.ECS.GetSelectedItem()
	if err != nil {
		return nil
	}

	next, title := ecsDrillDown(gui.ecsDrill, row.name(), row.name())
	gui.ecsDrill = next
	gui.Views.ECS.Title = title

	return gui.drillECS()
}

// handleECSEscape is the "ecs" view's esc override: pops one drill level
// before falling through to the global esc handler at the top level.
func (gui *Gui) handleECSEscape(g *gocui.Gui, v *gocui.View) error {
	if gui.ecsDrill.level == ecsLevelClusters {
		return gui.escape()
	}

	next, title := ecsDrillUp(gui.ecsDrill)
	gui.ecsDrill = next
	gui.Views.ECS.Title = title

	return gui.drillECS()
}

// drillECS clears the panel's cached rows and re-selects the top line before
// kicking off the async, gen-checked load for the current drill level.
func (gui *Gui) drillECS() error {
	gui.Panels.ECS.SetSelectedLineIdx(0)
	gui.Panels.ECS.SetItems(nil)
	if err := gui.Panels.ECS.RerenderList(); err != nil {
		return err
	}
	return gui.loadECSList()
}

// loadECSList fetches the rows for the current drill level off the UI thread
// (WithWaitingStatus), dropping the result if a profile switch superseded it
// (gui.Gen check) while the AWS call was in flight.
func (gui *Gui) loadECSList() error {
	if gui.Client == nil {
		return nil
	}

	gen := gui.Gen
	level, cluster, service := gui.ecsDrill.level, gui.ecsDrill.cluster, gui.ecsDrill.service

	return gui.WithWaitingStatus("loading ecs", func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()

		rows, err := gui.fetchECSRows(ctx, level, cluster, service)
		if err != nil {
			return err
		}
		if gen != gui.Gen {
			// A later profile switch superseded this load while it was in flight.
			return nil
		}

		gui.Panels.ECS.SetItems(rows)
		return gui.Panels.ECS.RerenderList()
	})
}

func (gui *Gui) fetchECSRows(ctx context.Context, level ecsDrillLevel, cluster, service string) ([]*ecsRow, error) {
	switch level {
	case ecsLevelServices:
		services, err := gui.Client.ListECSServices(ctx, cluster)
		if err != nil {
			return nil, err
		}
		rows := make([]*ecsRow, len(services))
		for i := range services {
			rows[i] = &ecsRow{Kind: ecsRowKindService, Service: &services[i]}
		}
		return rows, nil
	case ecsLevelTasks:
		ecsTasks, err := gui.Client.ListECSTasks(ctx, cluster, service)
		if err != nil {
			return nil, err
		}
		rows := make([]*ecsRow, len(ecsTasks))
		for i := range ecsTasks {
			rows[i] = &ecsRow{Kind: ecsRowKindTask, Task: &ecsTasks[i]}
		}
		return rows, nil
	default:
		clusters, err := gui.Client.ListECSClusters(ctx)
		if err != nil {
			return nil, err
		}
		rows := make([]*ecsRow, len(clusters))
		for i := range clusters {
			rows[i] = &ecsRow{Kind: ecsRowKindCluster, Cluster: &clusters[i]}
		}
		return rows, nil
	}
}
