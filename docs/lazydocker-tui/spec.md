# lazydocker-tui build loop — spec

THE CONTRACT is `.plans/lazydocker-tui/clone-lazydocker-tui.md` (status: approved, 19/19 changes walked and approved 2026-07-07). This file summarizes the hard rules; read the relevant contract section(s) before building each ticket, don't re-derive design from scratch.

## Goal

Replace lazyaws's Bubble Tea + Lipgloss UI (`ui/` package, tab-based single-model Elm architecture) with a faithful architectural port of lazydocker's gocui TUI: 7 stacked side panels (profile, ECS, EC2, S3, EKS, ECR, secrets), a main panel on the right with per-item tabs, a bottom info line, `x` options menu, confirmation popups, `/` filtering, mouse support, screen modes (normal/half/full). `apps/aws` and `config` are UI-agnostic and stay as-is.

## Reference

Upstream: https://github.com/jesseduffield/lazydocker (MIT, © 2018 Jesse Duffield). We PORT the architecture (adapting Docker concepts to AWS), not just copy verbatim — MIT permits this, attribution is a hard rule (see below).

SOURCE reference clone: `/tmp/lazydocker-ref`. If it doesn't exist when a ticket needs to check exact upstream file/line references, clone it: `git clone --depth 1 https://github.com/jesseduffield/lazydocker /tmp/lazydocker-ref`. Read-only, never modify.

## Attribution (hard rule — ticket `s6-attribution`)

README Credits section + `ACKNOWLEDGMENTS.md` carrying lazydocker's full MIT license text (with the copyright line). Required for the port to be license-compliant; don't skip or defer past stage 6.

## Load-bearing behaviors — never regress these

- **Profile switch resets everything**: all panel state, cursors, drill levels, and swaps the `*awsapp.Client`.
- **Stale async results are dropped** via a generation counter (`gui.Gen`) checked in EVERY async completion handler — not just panel loads, also detail tabs and log tickers.
- **Secret values are lazy**: `GetSecretDetails` never fetches the value (avoids a `GetSecretValue` CloudTrail event); the value is fetched only on explicit reveal (`v`) and re-masked when leaving the item.
- **ECS is a 3-level drill** (clusters → services → tasks), retaining parent context.
- AGENTS.md rules apply throughout: minimal `main.go`, centralized key handling (`ui/keybindings.go` IS the center), no `ctx` shadowing (`timeoutCtx`), short startup timeouts, always ensure region.

## Green gate — trust the exit code, never commit red

```
make lint test
```
(`go vet ./...` + `gofmt -l .` check + `go test ./...`.) All must exit 0. Noisy `go vet`/test output on an otherwise-passing run is fine — `$?` decides, not the text.

## Branch discipline

Local-only branch `lazydocker-tui`, branched off `main`. This repo has **no remote configured** — never push (nothing to push to), never `git reset --hard` without explicit human sign-off. The branch carries pre-existing WIP from `main` touching old `ui/*.go` files and `apps/aws/*.go` — ticket `s2-bootstrap-delete-old-ui` supersedes and deletes that old-UI WIP as part of the port itself; don't try to preserve or merge it, it predates this plan.

## Ticket order

`fix-*` / `rev-*` tickets (only if a reviewer pair is added later via `loopctl pair-init`) ALWAYS before staged tickets. Otherwise: build the topmost `- [ ]` ticket in `backlog.md` not yet in `built.md`. The backlog is already ordered `s1` → `s6` to match the plan's §3 "Order of landing" dependency chain (each stage compiles + `make lint test` green before the next lands) — do not jump ahead to a later-stage ticket even if it looks easier or independent.

## Splitting oversized tickets

Several tickets port large single upstream files (500+ lines: `gui.go` 514, `keybindings.go` 613, `arrangement.go` 227, TaskManager 144...). If a ticket doesn't fit one reviewable cycle, split it into `<id>a`, `<id>b`, ... sub-tickets appended to `backlog.md` (ids are append-only, never renumber) rather than half-building and leaving the gate red.

## AWS console feature-parity additions

Tickets marked "+ parity" fold in HIGH/MEDIUM-priority gaps found by researching AWS's own console per service (2026-07-07) against the plan's original v1 scope — see the `> Revised` blocks under contract §2.10–2.13 and the additions under §2.14–2.15 for the full per-item list, priority tags, and the explicit "dropped LOW" notes. Don't reintroduce dropped LOW items without asking the human first.

## Known dependency surfaced during walkthrough

Ticket `s3-ecs-backend-exec` (new `apps/aws` method backing ECS Exec) must land before `s3-ecs-exec-action` wires the UI action to it — this was originally an open question in the plan ("ECS exec... backend method doesn't exist yet") that got resolved into v1 scope, so the backend piece is now a real dependency, not a deferral.

## Known risk surface (from contract §4 — read before touching these areas)

- gocui fork API drift: pin whatever lazydocker's current go.mod pins, don't chase master.
- AWS latency ≠ docker-socket latency: every main-tab `Render` MUST run through TaskManager (cancelable), never a synchronous call in a handler.
- Profile-switch races: gen counter must be checked in EVERY async completion.
- Subprocess suspend/resume (SSM, editor, kubeconfig): terminal corruption if gocui suspend isn't paired with `PauseBackgroundThreads`.
- 7 side panels vs terminal height: squashed-mode threshold math changes with 7 panels vs upstream's fewer; verify at 80×24.
- Secret value in memory: plaintext only in task-render scope, never in panel item state.
