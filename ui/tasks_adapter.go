// tasks_adapter.go — the lazyaws port of lazydocker's pkg/gui/tasks_adapter.go (MIT, © 2018 Jesse Duffield).
// Gui-level wrappers over ui/tasks.TaskManager: every main-panel render goes through a cancelable task so navigating away mid-AWS-call cancels the fetch.
package ui

import (
	"context"
	"time"

	"github.com/jesseduffield/gocui"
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
		Wrap:          gui.Config.User.Gui.WrapMainPanel,
	})
}

func (gui *Gui) NewTask(opts TaskOpts) tasks.TaskFunc {
	return func(ctx context.Context) {
		// f(ctx) runs on TaskManager's own background goroutine (ui/tasks/tasks.go), so these view-field writes must go through g.Update like every other view mutation, or they race the render loop.
		gui.g.Update(func(*gocui.Gui) error {
			mainView := gui.Views.Main
			mainView.Autoscroll = opts.Autoscroll
			mainView.Wrap = opts.Wrap
			return nil
		})

		opts.Func(ctx)
	}
}

type TickerTaskOpts struct {
	Duration   time.Duration
	Before     func(ctx context.Context)
	Func       func(ctx context.Context, notifyStopped chan struct{})
	Autoscroll bool
	Wrap       bool
}

// NewTickerTask makes a task that repeats Func once per Duration until the context is cancelled (navigating away) or Func itself signals notifyStopped.
// Reimplements ui/tasks.TaskManager's own ticker loop as a plain func(ctx) rather than calling it, because this closure is itself handed to NewTask — calling TaskManager.NewTickerTask here would schedule a second, nested task.
func (gui *Gui) NewTickerTask(opts TickerTaskOpts) tasks.TaskFunc {
	notifyStopped := make(chan struct{}, 10)

	task := func(ctx context.Context) {
		if opts.Before != nil {
			opts.Before(ctx)
		}
		tickChan := time.NewTicker(opts.Duration)
		defer tickChan.Stop()
		// calling Func first so we're not waiting for the first tick
		opts.Func(ctx, notifyStopped)
		for {
			select {
			case <-notifyStopped:
				return
			case <-ctx.Done():
				return
			case <-tickChan.C:
				opts.Func(ctx, notifyStopped)
			}
		}
	}

	return gui.NewTask(TaskOpts{
		Autoscroll: opts.Autoscroll,
		Wrap:       opts.Wrap,
		Func:       task,
	})
}
