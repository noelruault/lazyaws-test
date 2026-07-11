// s3_objects.go — the S3 panel's Objects tab (contract §2.12, split from s5-s3-panela): a prefix-drill folder browser rendered INTO the main view's content, with its own selectable cursor. This is a new mechanism — every other panel's "selection" lives in the SIDE panel (SideListPanel); Objects is the first main-tab to hold its own selection state, so the cursor and its nav are handled entirely here rather than through panels.SideListPanel.
package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/fatih/color"
	"github.com/jesseduffield/gocui"

	"github.com/noelruault/lazyaws/apps/aws"
	"github.com/noelruault/lazyaws/ui/tasks"
	"github.com/noelruault/lazyaws/ui/types"
	"github.com/noelruault/lazyaws/ui/utils"
)

// s3ObjectsState is the Objects tab's position, kept on Gui (same shape as gui.ecsDrill): which bucket/prefix is being browsed, which row is under the cursor, and the last-fetched listing the cursor/enter/menu handlers act on.
type s3ObjectsState struct {
	bucket  string
	prefix  string
	cursor  int
	objects []aws.S3Object
}

// s3ObjectsMoveCursor clamps the cursor within [0, len(state.objects)-1]. Pure
// (no Gui), unit-testable without a running gocui backend, mirrors ecsDrillDown/Up.
func s3ObjectsMoveCursor(state s3ObjectsState, delta int) s3ObjectsState {
	if len(state.objects) == 0 {
		state.cursor = 0
		return state
	}
	next := state.cursor + delta
	if next < 0 {
		next = 0
	}
	if next > len(state.objects)-1 {
		next = len(state.objects) - 1
	}
	state.cursor = next
	return state
}

// s3ObjectsDrillDown descends into the folder at the cursor row, dropping the stale listing (a fresh one is fetched for the new prefix) and resetting the cursor to 0. No-op if the cursor is out of range or the row isn't a folder, callers use this to distinguish "drill" from "download" on enter.
func s3ObjectsDrillDown(state s3ObjectsState) s3ObjectsState {
	if state.cursor < 0 || state.cursor >= len(state.objects) {
		return state
	}
	row := state.objects[state.cursor]
	if !row.IsFolder {
		return state
	}
	return s3ObjectsState{bucket: state.bucket, prefix: row.Key}
}

// s3ObjectsDrillUp pops the last "/"-delimited segment off prefix. No-op at the bucket root (prefix "") — callers guard that case themselves, same pattern as ecsDrillUp's top-level no-op.
func s3ObjectsDrillUp(state s3ObjectsState) s3ObjectsState {
	if state.prefix == "" {
		return state
	}
	trimmed := strings.TrimSuffix(state.prefix, "/")
	if idx := strings.LastIndex(trimmed, "/"); idx >= 0 {
		return s3ObjectsState{bucket: state.bucket, prefix: trimmed[:idx+1]}
	}
	return s3ObjectsState{bucket: state.bucket, prefix: ""}
}

// renderS3Objects is the Objects MainTab's Render function. A bucket switch
// (detected by comparing to the last-rendered bucket) resets prefix/cursor to the bucket root; returning to an already-browsed bucket keeps its position.
func (gui *Gui) renderS3Objects(bucket *aws.Bucket) tasks.TaskFunc {
	if gui.s3Objects.bucket != bucket.Name {
		gui.s3Objects = s3ObjectsState{bucket: bucket.Name}
	}
	return gui.NewTask(TaskOpts{Wrap: true, Func: func(ctx context.Context) {
		gui.loadS3ObjectsAndRender(ctx)
	}})
}

// loadS3ObjectsAndRender fetches the current prefix's listing and re-renders, gen-checked (spec.md: every async completion, not just panel loads).
func (gui *Gui) loadS3ObjectsAndRender(ctx context.Context) {
	gen := gui.Gen
	bucket, prefix := gui.s3Objects.bucket, gui.s3Objects.prefix

	fetchCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	result, err := gui.Client.ListObjects(fetchCtx, bucket, prefix, nil)
	if gen != gui.Gen {
		return
	}
	if err != nil {
		gui.RenderStringMain("error loading objects: " + err.Error())
		return
	}

	gui.s3Objects.objects = result.Objects
	gui.s3Objects = s3ObjectsMoveCursor(gui.s3Objects, 0)
	gui.RenderStringMain(formatS3Objects(gui.s3Objects))
}

// reloadS3Objects re-queues loadS3ObjectsAndRender as a cancelable task, for handlers (drill down/up) that need a fresh listing outside the initial
// ContextState.Render path.
func (gui *Gui) reloadS3Objects() error {
	return gui.QueueTask(gui.NewTask(TaskOpts{Wrap: true, Func: func(ctx context.Context) {
		gui.loadS3ObjectsAndRender(ctx)
	}}))
}

// formatS3Objects renders the current listing as a table with the cursor row highlighted (contract: "cursor-highlighted line") — the whole content is re-rendered on every cursor move since this codebase has no per-line selection primitive outside SideListPanel (see file doc comment).
func formatS3Objects(state s3ObjectsState) string {
	header := fmt.Sprintf("s3://%s/%s\n\n", state.bucket, state.prefix)
	if len(state.objects) == 0 {
		return header + "(empty)\n"
	}

	rows := make([][]string, len(state.objects))
	for i, obj := range state.objects {
		rows[i] = s3ObjectRowCells(obj, state.prefix)
	}
	table, err := utils.RenderTable(rows)
	if err != nil {
		return header + err.Error()
	}

	out := header
	for i, line := range strings.Split(table, "\n") {
		if i == state.cursor {
			out += utils.ColoredString("> "+line, color.FgCyan) + "\n"
			continue
		}
		out += "  " + line + "\n"
	}
	return out
}

func s3ObjectRowCells(obj aws.S3Object, prefix string) []string {
	name := strings.TrimPrefix(obj.Key, prefix)
	if obj.IsFolder {
		return []string{"[dir]", name, "-", "-", "-"}
	}
	return []string{"", name, formatByteCount(float64(obj.Size)), obj.StorageClass, obj.LastModified}
}

// isS3ObjectsActive reports whether the main view is currently showing the S3 panel's Objects tab — the gate every S3-specific main-view key dispatch below checks before acting, so other panels' main tabs are unaffected.
func (gui *Gui) isS3ObjectsActive() bool {
	mv := gui.Views.Main
	if mv.ParentView == nil || mv.ParentView.Name() != "s3" {
		return false
	}
	if mv.TabIndex < 0 || mv.TabIndex >= len(mv.Tabs) {
		return false
	}
	return mv.Tabs[mv.TabIndex] == "Objects"
}

// handleMainUp/handleMainDown replace the generic scrollUpMain/scrollDownMain main-view bindings: when the Objects tab is active they move the objects cursor instead of scrolling, otherwise they fall through to the original scroll behavior unchanged.
func (gui *Gui) handleMainUp() error {
	if gui.isS3ObjectsActive() {
		gui.s3Objects = s3ObjectsMoveCursor(gui.s3Objects, -1)
		content := formatS3Objects(gui.s3Objects)
		gui.reRenderStringMain(content)
		gui.focusS3ObjectsCursor(content)
		return nil
	}
	return gui.scrollUpMain()
}

func (gui *Gui) handleMainDown() error {
	if gui.isS3ObjectsActive() {
		gui.s3Objects = s3ObjectsMoveCursor(gui.s3Objects, 1)
		content := formatS3Objects(gui.s3Objects)
		gui.reRenderStringMain(content)
		gui.focusS3ObjectsCursor(content)
		return nil
	}
	return gui.scrollDownMain()
}

// handleMainEnter drills into a folder row or downloads a file row. A no-op on every other panel's main tab (Objects is the only one with a cursor).
func (gui *Gui) handleMainEnter() error {
	if !gui.isS3ObjectsActive() {
		return nil
	}
	if gui.s3Objects.cursor < 0 || gui.s3Objects.cursor >= len(gui.s3Objects.objects) {
		return nil
	}

	obj := gui.s3Objects.objects[gui.s3Objects.cursor]
	if obj.IsFolder {
		gui.s3Objects = s3ObjectsDrillDown(gui.s3Objects)
		return gui.reloadS3Objects()
	}
	return gui.handleS3ObjectDownload(obj)
}

// handleMainEscape pops one prefix level while browsing a subfolder, otherwise falls through to the original main-view esc behavior (return to the side panel).
func (gui *Gui) handleMainEscape(g *gocui.Gui, v *gocui.View) error {
	if gui.isS3ObjectsActive() && gui.s3Objects.prefix != "" {
		gui.s3Objects = s3ObjectsDrillUp(gui.s3Objects)
		return gui.reloadS3Objects()
	}
	return gui.handleExitMain(g, v)
}

// handleMainAction opens the selected object's actions menu (versions, presigned URL). A no-op outside the Objects tab or on a folder row.
func (gui *Gui) handleMainAction() error {
	if !gui.isS3ObjectsActive() {
		return nil
	}
	if gui.s3Objects.cursor < 0 || gui.s3Objects.cursor >= len(gui.s3Objects.objects) {
		return nil
	}
	obj := gui.s3Objects.objects[gui.s3Objects.cursor]
	if obj.IsFolder {
		return nil
	}

	bucket := gui.s3Objects.bucket
	items := []*types.MenuItem{
		{Label: "Versions", OnPress: func() error { return gui.handleS3ObjectVersions(bucket, obj.Key) }},
		{Label: "Presigned URL (1h)", OnPress: func() error { return gui.handleS3PresignedURL(bucket, obj.Key) }},
	}
	return gui.Menu(CreateMenuOptions{Title: "Object: " + obj.Key, Items: items})
}

// handleS3ObjectDownload prompts for a local destination (defaulting to the object's base filename) then downloads off the UI thread.
func (gui *Gui) handleS3ObjectDownload(obj aws.S3Object) error {
	bucket := gui.s3Objects.bucket
	key := obj.Key
	defaultDest := key[strings.LastIndex(key, "/")+1:]

	return gui.createPromptPanel(fmt.Sprintf("Local destination for %s (default: %s)", key, defaultDest), func(g *gocui.Gui, v *gocui.View) error {
		dest := gui.trimmedContent(v)
		if dest == "" {
			dest = defaultDest
		}
		return gui.WithWaitingStatus("downloading "+key, func() error {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			defer cancel()
			return gui.Client.DownloadObject(ctx, bucket, key, dest)
		})
	})
}

// handleS3ObjectVersions fetches the object's versions off the UI thread, then shows them as a menu; picking one confirms a restore. Popup creation is wrapped in gui.g.Update since we're inside a WithWaitingStatus background goroutine here (same fetch-then-g.Update-wrapped-popup shape as s4-ec2-parity-mediumb's picker — see lessons.md).
func (gui *Gui) handleS3ObjectVersions(bucket, key string) error {
	return gui.WithWaitingStatus("loading versions", func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		versions, err := gui.Client.ListObjectVersions(ctx, bucket, key)
		if err != nil {
			return err
		}

		gui.g.Update(func(g *gocui.Gui) error {
			items := make([]*types.MenuItem, 0, len(versions))
			for _, v := range versions {
				version := v
				label := fmt.Sprintf("%s  %s  %s", version.VersionId, formatByteCount(float64(version.Size)), version.LastModified)
				if version.IsLatest {
					label += " (latest)"
				}
				items = append(items, &types.MenuItem{
					Label:   label,
					OnPress: func() error { return gui.handleS3RestoreVersionConfirm(bucket, key, version) },
				})
			}
			return gui.Menu(CreateMenuOptions{Title: "Versions of " + key, Items: items})
		})
		return nil
	})
}

// handleS3RestoreVersionConfirm confirmation-gates a version restore — this runs from a menu OnPress (already on the UI thread), so createConfirmationPanel is called directly, no g.Update wrap needed (matches ec2_actions.go's Terminate).
func (gui *Gui) handleS3RestoreVersionConfirm(bucket, key string, version aws.S3ObjectVersion) error {
	prompt := fmt.Sprintf("Restore %s to version %s? This becomes the new current version.", key, version.VersionId)
	return gui.createConfirmationPanel("Restore version", prompt, func(g *gocui.Gui, v *gocui.View) error {
		return gui.WithWaitingStatus("restoring "+key, func() error {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			return gui.Client.CopyObjectVersion(ctx, bucket, key, version.VersionId)
		})
	}, nil)
}

// handleS3PresignedURL generates a 1-hour presigned URL and shows it in a read-only popup (no clipboard dep, ticket's call if one gets added later).
func (gui *Gui) handleS3PresignedURL(bucket, key string) error {
	return gui.WithWaitingStatus("generating presigned url", func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		url, err := gui.Client.GeneratePresignedURL(ctx, bucket, key, 3600)
		if err != nil {
			return err
		}

		gui.g.Update(func(g *gocui.Gui) error {
			return gui.createConfirmationPanel("Presigned URL (expires in 1h)", url, func(g *gocui.Gui, v *gocui.View) error { return nil }, nil)
		})
		return nil
	})
}

// focusS3ObjectsCursor scrolls the main view's origin to keep the cursor-highlighted row visible, same mechanism as FocusY for SideListPanel but for the main view.
// The cursor's rendered line is at offset 2 (header: bucket/prefix + blank) + cursor index.
func (gui *Gui) focusS3ObjectsCursor(content string) {
	gui.g.Update(func(g *gocui.Gui) error {
		mv, err := g.View("main")
		if err != nil {
			return nil
		}
		// Count total lines in rendered content and find the cursor's line number.
		lines := strings.Split(strings.TrimRight(content, "\n"), "\n")
		lineCount := len(lines)
		selectedY := 2 + gui.s3Objects.cursor

		gui.FocusY(selectedY, lineCount, mv)
		return nil
	})
}
