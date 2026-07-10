// ecs_exec.go — the ECS panel's `e` action (contract §2.10 HIGH parity: ECS
// Exec, `aws ecs execute-command`): opens an interactive shell into a running
// task's container. Same suspend/resume subprocess pattern as EC2 SSM connect
// (ui/subprocess.go, ui/ec2_connect.go); confirmation-gated since it opens a
// live shell into a production container.
package ui

import (
	"fmt"

	"github.com/fatih/color"
	"github.com/jesseduffield/gocui"

	"github.com/noelruault/lazyaws/apps/aws"
	"github.com/noelruault/lazyaws/ui/types"
)

// handleECSExec only applies at the task drill level; a cluster/service row has
// no container to exec into.
func (gui *Gui) handleECSExec(g *gocui.Gui, v *gocui.View) error {
	if gui.ecsDrill.level != ecsLevelTasks {
		return nil
	}
	row, err := gui.Panels.ECS.GetSelectedItem()
	if err != nil || row.Kind != ecsRowKindTask {
		return nil
	}
	task := row.Task
	if len(task.Containers) == 0 {
		return nil
	}
	if len(task.Containers) == 1 {
		return gui.confirmECSExec(task, task.Containers[0].Name)
	}

	items := make([]*types.MenuItem, len(task.Containers))
	for i, c := range task.Containers {
		items[i] = &types.MenuItem{Label: c.Name, OnPress: func() error {
			return gui.confirmECSExec(task, c.Name)
		}}
	}
	return gui.Menu(CreateMenuOptions{Title: "Exec into container", Items: items})
}

// confirmECSExec asks for confirmation, then runs the exec session as a
// suspend/resume subprocess (never a synchronous AWS/SSM call in the handler).
func (gui *Gui) confirmECSExec(task *aws.ECSTask, containerName string) error {
	prompt := ecsExecPrompt(containerName, task.ID)
	cluster := gui.ecsDrill.cluster
	return gui.createConfirmationPanel("ECS Exec", prompt, func(g *gocui.Gui, v *gocui.View) error {
		return gui.WithWaitingStatus("starting ECS exec session", func() error {
			return gui.runSubprocess(gui.Client.ExecECSTask(cluster, task.Arn, containerName))
		})
	}, nil)
}

// ecsExecPrompt names both the container and the task (contract: destructive/
// sensitive confirmations must name what they act on) and colors it red.
func ecsExecPrompt(containerName, taskID string) string {
	return color.New(color.FgRed).SprintFunc()(fmt.Sprintf("Exec into container %s on task %s? Opens an interactive shell.", containerName, taskID))
}
