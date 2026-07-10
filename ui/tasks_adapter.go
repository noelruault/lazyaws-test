// tasks_adapter.go — the lazyaws port of lazydocker's pkg/gui/tasks_adapter.go (MIT, © 2018 Jesse Duffield).
// Gui-level wrappers over ui/tasks.TaskManager: every main-panel render goes through
// a cancelable task so navigating away mid-AWS-call cancels the fetch.
// ponytail: NewTickerTask (repeating main-view task, upstream tasks_adapter.go) is not
// ported yet — first caller is the ECS logs tab (s3-ecs-panel-drill); port it there.
package ui

import (
	"context"

	"github.com/noelruault/lazyaws/ui/tasks"
)

func (gui *Gui) QueueTask(f func(ctx context.Context)) error {
	return gui.taskManager.NewTask(f)
}

type RenderStringTaskOpts struct {
	Autoscroll    bool
	Wrap          bool
	GetStrContent func() string
}

type TaskOpts struct {
	Autoscroll bool
	Wrap       bool
	Func       func(ctx context.Context)
}

func (gui *Gui) NewRenderStringTask(opts RenderStringTaskOpts) tasks.TaskFunc {
	taskOpts := TaskOpts{
		Autoscroll: opts.Autoscroll,
		Wrap:       opts.Wrap,
		Func: func(ctx context.Context) {
			gui.RenderStringMain(opts.GetStrContent())
		},
	}

	return gui.NewTask(taskOpts)
}

// NewSimpleRenderStringTask assumes it's cheap to obtain the content (otherwise pass a function that returns the content).
func (gui *Gui) NewSimpleRenderStringTask(getContent func() string) tasks.TaskFunc {
	return gui.NewRenderStringTask(RenderStringTaskOpts{
		GetStrContent: getContent,
		Autoscroll:    false,
		// ponytail: Wrap hardcoded true until s6-user-config adds Gui.WrapMainPanel (same default as resetMainView).
		Wrap: true,
	})
}

func (gui *Gui) NewTask(opts TaskOpts) tasks.TaskFunc {
	return func(ctx context.Context) {
		mainView := gui.Views.Main
		mainView.Autoscroll = opts.Autoscroll
		mainView.Wrap = opts.Wrap

		opts.Func(ctx)
	}
}
