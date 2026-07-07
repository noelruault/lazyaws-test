---
plan: clone-lazydocker-tui
title: Rewrite lazyaws UI as a lazydocker-style gocui TUI
created: 2026-07-07
owner: @noelruault
status: approved
walkthrough:
  last_run: 2026-07-07T12:11:51Z
  completed_at: 2026-07-07T12:11:51Z
execution:
  started: null
  completed: null
  prs: []
tags: [tui, gocui, rewrite]
---

# Clone lazydocker's TUI for lazyaws

**Reference implementation:** https://github.com/jesseduffield/lazydocker (MIT, © 2018 Jesse Duffield).
A shallow clone for study lives at the scratchpad path used during planning; when executing, re-clone:
`git clone --depth 1 https://github.com/jesseduffield/lazydocker /tmp/lazydocker-ref`
Every section below cites the upstream file (`pkg/gui/...`) that is the source of the design. We are porting the **architecture and look** into our own code, adapting it from Docker to AWS. Where code is adapted closely, MIT permits it — attribution is mandated in §2.2.

## 1. Summary

Replace the current Bubble Tea + Lipgloss UI (`ui/` package, tab-based single-model Elm architecture) with a faithful port of lazydocker's gocui TUI: stacked side panels on the left ([1] profile, [2] ECS, [3] EC2, [4] S3, [5] EKS, [6] ECR, [7] secrets), a main panel on the right with per-item tabs, a bottom info line, `x` options menu, confirmation popups, `/` filtering, mouse support, and screen modes (normal/half/full). The `apps/aws` backend and `config` package are UI-agnostic and stay; the aws package already exposes far more than the old UI consumed (EC2 mutations, S3 ops, ECR images/scans, CloudWatch metrics, SSM sessions), so the new UI immediately gets richer without backend work.

Load-bearing behaviors from the old UI that MUST survive the rewrite (they are encoded in `ui/app_test.go`):
- **Profile switch resets everything** (all panel state, cursors, drill levels) and swaps the `*awsapp.Client`.
- **Stale async results are dropped** — old UI used a `loadGen` generation counter; the port keeps a generation counter on the Gui state (task cancellation alone is not enough, a task may already have returned).
- **Secret values are lazy** — `GetSecretDetails` never fetches the value (avoids a `GetSecretValue` CloudTrail event); the value is fetched only on explicit reveal (`v`) and re-masked when leaving the item.
- **ECS is a 3-level drill** (clusters → services → tasks) retaining parent context, per AGENTS.md.

AGENTS.md rules still apply: minimal `main.go`, centralized key handling, no `ctx` shadowing (`timeoutCtx`), short startup timeouts, always ensure region.

## 2. Changes

### 2.1 Dependencies: swap bubbletea → gocui stack
✅ APPROVED 2026-07-07

**File:** `go.mod`

Remove `github.com/charmbracelet/bubbletea`, `github.com/charmbracelet/lipgloss` (and their transitive tree). Add:

- `github.com/jesseduffield/gocui` — the fork lazydocker pins (`v0.3.1-0.20240418080333-...` or newer); has `NewGuiOpts{OutputMode: OutputTrue, Headless}`, `TitlePrefix`, `FrameRunes`, `Tabs`/`TabIndex` on views. The upstream `jroimartin/gocui` lacks all of this — must be the fork.
- `github.com/jesseduffield/lazycore` — for `pkg/boxlayout` (window arrangement) and `pkg/utils`.
- `github.com/mattn/go-runewidth`, `github.com/fatih/color`, `github.com/samber/lo` (used pervasively by the ported gui code).

Deliberately NOT adding: `go-deadlock` (plain `sync.Mutex`), `logrus` (use `log/slog` writing to `~/.lazyaws/debug.log` when `-debug` flag set, discard otherwise), `i18n` (English literals inline), `go-throttle` (a 50ms throttle is ~10 lines with `time.Timer`; write it in `ui/utils.go`).

### 2.2 Attribution: credit lazydocker
✅ APPROVED 2026-07-07

**Files:** `README.md`, `ACKNOWLEDGMENTS.md` (new)

- README gets a "Credits" section: UI design and architecture ported from [lazydocker](https://github.com/jesseduffield/lazydocker) by Jesse Duffield, MIT licensed.
- `ACKNOWLEDGMENTS.md` carries lazydocker's full MIT license text (copyright line included) as required for adapted code.

### 2.3 `ui/tasks/`: TaskManager port
✅ APPROVED 2026-07-07

**Files:** `ui/tasks/tasks.go` (new)

Port of `pkg/tasks/tasks.go` (144 lines). One-task-at-a-time manager for the main panel: `NewTask(f func(ctx context.Context))` cancels+awaits the previous task before starting the next (taskID check so rapid navigation skips intermediate renders); `NewTickerTask(duration, before, f)` for auto-refreshing tabs (ECS logs tail, EC2 metrics). `Close()` with 3s kill timeout on app exit. Swap `deadlock.Mutex`→`sync.Mutex`, logrus→slog. This is what makes AWS calls cancelable when the user navigates away mid-fetch.

### 2.4 `ui/panels/`: generic panel machinery port
✅ APPROVED 2026-07-07

**Files:** `ui/panels/list_panel.go`, `ui/panels/filtered_list.go`, `ui/panels/side_list_panel.go`, `ui/panels/context_state.go` (new)

Port of `pkg/gui/panels/` (~500 lines total). The heart of the design:

- `FilteredList[T]` — full item set + filtered index view; `Filter(fn)`, `Sort(fn)`, `TryGet(i)`.
- `ListPanel[T]` — `FilteredList` + `*gocui.View` + `SelectedIdx`, cursor clamp, next/prev line.
- `SideListPanel[T comparable]` — everything a left panel needs, declaratively: `GetTableCells func(T) []string` (columns auto-padded via `utils.RenderTable`), `Sort`, `Filter`, `OnSelect`, `OnClick`, `NoItemsMessage`, `Hide func() bool`, `DisableFilter`. `RerenderList()` re-renders the whole view; `HandleSelect()` triggers the main-panel render through `ContextState`.
- `ContextState[T]` — per-item main-panel tabs: `GetMainTabs() []MainTab[T]` where `MainTab{Key, Title, Render func(T) tasks.TaskFunc}`, plus `GetItemContextCacheKey(T) string` so the main panel only re-renders when item identity/state actually changed (the `ObjectKey` mechanism, upstream `gui.go:452`).
- The `IGui` interface (`side_list_panel.go:69`) decouples panels from the Gui struct — port as-is.

Every AWS panel in §2.9–2.15 is then just a `SideListPanel[T]` literal + render functions, exactly like upstream `volumes_panel.go:18` builds one.

### 2.5 `ui/`: Gui core — views, layout, arrangement, focus
✅ APPROVED 2026-07-07 (covers §2.5–2.6)

**Files:** `ui/gui.go`, `ui/views.go`, `ui/layout.go`, `ui/arrangement.go`, `ui/focus.go`, `ui/view_helpers.go`, `ui/theme.go`, `ui/utils.go` (all new; old `ui/*.go` deleted per §2.19)

Ports of the same-named upstream files:

- **`gui.go`** (upstream 514 lines): `Gui` struct wrapping `*gocui.Gui` + `guiState{ViewStack, Panels, ScreenMode, Filter}` + `Panels` struct + `TaskManager` + `ErrorChan`. `Run()` sets up gocui (`OutputTrue`, mouse on), registers two managers (`layout`, `getFocusLayout`), creates views, binds keys, focuses initial view, starts background goroutines, runs MainLoop. Replace docker-specific pieces: no event stream (§2.17 covers refresh), no container-stats monitor. Keep `goEvery` + `PauseBackgroundThreads` (needed when suspending to a subprocess, §2.11/§2.13). Add lazyaws state: `Client *awsapp.Client`, `Gen int` (generation counter), `Profiles []string`.
- **`views.go`** (upstream 224 lines): `Views` struct with one `*gocui.View` per window; ordered `viewNameMapping` list; `createAllViews()` sets `FrameRunes` (rounded default, configurable single/double/hidden), `Highlight`, `SelBgColor`, `TitlePrefix` (`[1]`…`[7]`), titles. lazyaws views: `profile, ecs, ec2, s3, eks, ecr, secrets, main, options, information, appStatus, filterPrefix, filter, menu, confirmation, limit`.
- **`arrangement.go`** (upstream 227 lines): boxlayout tree — side column (weight from `sidePanelWidth` config ratio, default 0.333) + main; portrait mode when width ≤ 84 && height > 45; bottom info row height 1; side panel children with accordion mode (focused panel weight 2), squashed mode for short terminals (< 28 rows → unfocused panels shrink to 1–3 rows), full/half screen modes. Profile panel behaves like upstream's project panel: fixed `Size: 3` when unfocused, expands focused.
- **`layout.go`** (upstream 135): the per-frame manager translating boxlayout dimensions into `SetView` calls; hidden views get full-size background placement so lazy-rendered content sizes correctly. Plus `focusPointInView`.
- **`focus.go`** (from upstream `view_helpers.go`/`focus.go`): `switchFocus`/`returnFocus` with `ViewStack`, popup handling, `FocusY` cursor-follow, `newLineFocused` dispatch.
- **`view_helpers.go`**: `renderString`, `setViewContent`, `trimmedContent`, scroll helpers (PgUp/PgDn/Ctrl-U/Ctrl-D on main, autoscroll on End, top on Home), `renderOptionsMap`.
- **`theme.go`**: map config color names → `gocui.Attribute` (upstream 19 lines).
- **`utils.go`**: `RenderTable` (column padding), `WithPadding`, `FormatMap`, `Decolorise`, the 50ms refresh throttle. Small ports from `lazydocker/pkg/utils` — check what `lazycore/pkg/utils` already exports first and import instead of porting where possible.

### 2.6 `ui/keybindings.go`: central binding table

**File:** `ui/keybindings.go` (new)

Port of upstream keybindings.go (613 lines): `Binding{ViewName, Key, Modifier, Handler, Description}` slice + `GetKey()` for the options bar. Global: `q`/`ctrl+c` quit (with optional confirm), `esc` cancel filter/return focus, PgUp/PgDn/ctrl+u/ctrl+d scroll main, `x` options menu, `[`/`]` prev/next main tab, `/` filter, `+`/`_` cycle screen mode, `1`–`7` jump to panel, arrow keys/`h`/`l` move between panels, `j`/`k`/arrows within lists, mouse click/wheel everywhere, `enter` focus main panel (scroll mode, esc returns), `R` global refresh.

Per-panel bindings live with their panel sections below and are merged into the one table (AGENTS.md: centralized navigation — the table IS the center).

### 2.7 Bottom line + filtering + status
✅ APPROVED 2026-07-07 (covers §2.7–2.8)

**Files:** `ui/options_menu_panel.go`, `ui/filtering.go`, `ui/app_status_manager.go` (new)

- Options view: context-sensitive key hints (`renderOptionsMap` — sorted `key: description` pairs, comma-joined), re-rendered on EVERY focus change via `renderPanelOptions()` (menu focused → menu options, confirmation → `y/enter`/`n/esc`, else global). This is a big part of the "polished" feel — hints always match the focused view.
- Information view: `lazyaws <version>` right-aligned; appStatus view: spinner via `statusManager` port. Spinner detail (upstream `utils.Loader()` + `app_status_manager.go`): glyph cycles `| / - \` indexed by wall-clock (50ms frame), a ticker goroutine re-renders appStatus every 50ms while any status is live; statuses stack (newest shown), removed by name on completion. `WithWaitingStatus(name, f)` wraps every mutating action: shows `<name> <spinner>` in bottom-left, on error routes to error popup. Bottom-line box sizing must account for status width (`arrangement.go` sizes the appStatus box to the rendered string width).
- Filtering (upstream `filtering.go`, 80 lines): `/` opens filter editor in bottom line, live re-filter of the focused panel on each keystroke, enter commits, esc clears. Works on any `SideListPanel` via `FilterString(view)`.
- Footer info from old UI (account ID, profile, region) moves into the **profile panel's unfocused 3-row summary** (like upstream project panel shows project name) — bottom line stays lazydocker-pure.

### 2.8 Popups: confirmation + menu

**Files:** `ui/confirmation_panel.go`, `ui/menu_panel.go` (new)

Ports (154 + 133 lines): centered auto-sized popups. `createConfirmationPanel(title, prompt, onConfirm, onClose)` (enter/esc), `createErrorPanel` (red title), `createPromptPanel` (editable). `Menu(CreateMenuOptions{Title, Items})` — a `SideListPanel[*MenuItem]` rendered in a popup with `LabelColumns` + `OnPress`; `x` options menu and all per-resource action menus build on it. `ui/types/types.go` for `MenuItem`.

Errors from `ErrorChan` → `createErrorPanel` (upstream `gui.go:217`). AWS throttling/expired-token errors land here; expired SSO token error message should name the fix (`aws sso login --profile X`).

### 2.9 Profile panel ([1], the "project panel" analogue)
✅ APPROVED 2026-07-07

**File:** `ui/profile_panel.go` (new)

`SideListPanel[string]` over `listAWSProfiles()` (port from old `ui/services.go` — parses `~/.aws/config` headers, keep as-is). Unfocused: 3 rows showing `profile ▸ region ▸ account-id` (or "no credentials"). Focused: expands, lists profiles, current one highlighted/bolded.

Main tabs for selected profile: **Credentials** (account id, region, cache state from `~/.lazyaws/session`, expiry) and **Config** (raw `~/.aws/config` section, rendered via task).

`enter` on a profile = the profile switch, the most delicate flow:
1. `gui.Gen++` (all in-flight results with old gen are dropped on arrival).
2. `WithWaitingStatus("switching profile")` → `awsapp.NewClientWithProfile(timeoutCtx, profile, region)` (15s budget, off the UI thread via TaskManager-independent goroutine).
3. On success: swap `gui.Client`, reset ALL panel state (SetItems(nil), SelectedIdx=0, ECS drill to level 0, secret reveal cleared), then trigger full refresh (§2.17).
4. On failure: error panel, keep old client and state.

Every async completion handler checks `msg.gen == gui.Gen` before touching state — port `TestProfileSwitchResetsState` and `TestStaleGenerationMsgsDropped` semantics.

### 2.10 ECS panel ([2]) — 3-level drill
✅ APPROVED 2026-07-07 (revised: added AWS console parity items, see below)

**File:** `ui/ecs_panel.go` (new)

The one panel that extends the pattern: `SideListPanel[*ecsRow]` where `ecsRow{Kind: cluster|service|task, Cluster, Service *awsapp.ECSService, Task *awsapp.ECSTask, ...}` plus a drill state `{level int, cluster string, service string}` kept on the panel.

- Level 0: rows = clusters (`ListECSClusters`). `enter` → level 1: rows = services of selected cluster (`ListECSServices`), panel title becomes `ECS: <cluster>`. `enter` → level 2: tasks (`ListECSTasks`), title `ECS: <cluster>/<service>`. `esc` pops one level (before falling through to global esc).
- Main tabs by kind:
  - cluster: **Config** (`LoadECSClusterData` — services summary, tags, console URL), **Tags**
  - service: **Config** (desired/running counts, task def, load balancers), **Deployments**, **Events** (`ECSDeployment`/`ECSEvent` already on the type)
  - task: **Config** (`ECSTaskConfig`: containers, port mappings, attachments), **Logs** (`GetECSTaskLogs`, rendered as `NewTickerTask` every 5s — a real log tail, better than old UI's static overlay)
- Cache task definitions as `ListECSTasks` already does internally.

`GetItemContextCacheKey` includes kind+arn+level so drill navigation always re-renders correctly.

> Revised 2026-07-07: AWS console feature-parity additions (research against docs.aws.amazon.com/AmazonECS), verified against upstream console/API docs, none of the plan's original scope was over-scoped:
> - **HIGH**: ECS Exec (`aws ecs execute-command`, confirmation-gated shell into a running task's container — biggest SRE day-2 win, was entirely missing); Update service action (desired count, force new deployment); Stop task (confirmation-gated); Health status (container health check + ALB/NLB target health) surfaced on task/service, distinct from raw `RUNNING` state; launch-type field (Fargate vs EC2) visible on cluster/service/task Config; Container Insights metrics (CPU/mem utilization, task/service counts) at cluster/service/task level — the plan had no metrics surface at all for ECS.
> - **MEDIUM**: Task definition families/revisions browse + diff (rollback/root-cause); Capacity providers display (Fargate/Fargate Spot/EC2 ASG split + weights); Container instances list for EC2-launch-type clusters (registered hosts, agent status, running-task count, draining state); Deployment circuit breaker/rollback status + blue-green (CodeDeploy) detail in the Deployments tab; Service auto scaling policies view (target tracking/step/scheduled, min/max).
> - Dropped (LOW, console-only/niche): service discovery/Cloud Map namespace display, ad-hoc "run task", per-resource tags beyond the cluster Tags tab.

### 2.11 EC2 panel ([3]) + actions + SSM subprocess
✅ APPROVED 2026-07-07 (revised: added AWS console parity items, see below)

**Files:** `ui/ec2_panel.go`, `ui/subprocess.go` (new)

`SideListPanel[*awsapp.Instance]` via `ListInstances`. Table cells: state-colored dot, name tag, instance-id, type, private IP. Sort: running first, then name.

Main tabs: **Config** (`GetInstanceDetails` — full detail render like upstream `volumeConfigStr` style with `WithPadding`), **Status** (`GetInstanceStatus` + scheduled events), **Metrics** (`GetInstanceMetrics` — plain text CPU/network/disk numbers; asciigraph later), **Tags**.

Actions menu on `enter`... no — `enter` focuses main (global rule). Actions on keys+menu, upstream container-panel style:
- `s` stop, `S` start (menu instead if key collision concerns), `r` conflicts with refresh — put ALL mutations behind `x`-style per-panel menu key `m`: Start / Stop / Reboot / Terminate, each wrapped in `createConfirmationPanel` + `WithWaitingStatus`, calling the existing `StartInstance`/`StopInstance`/`RebootInstance`/`TerminateInstance`.
- `c` connect: `CheckSSMConnectivity` then SSM session as **subprocess** — port upstream `subprocess.go` (72 lines): suspend gocui, `PauseBackgroundThreads=true`, run `aws ssm start-session --target i-xxx` attached to the tty, resume on exit. This replaces `LaunchSSMSession`'s open-a-terminal-emulator hack; keep that function for non-tty fallback.

Terminate is destructive: confirmation prompt must include the instance name AND id, and require typing nothing extra (single confirm) but be visually red.

> Revised 2026-07-07: AWS console feature-parity additions (research against the EC2 console/docs), none of the plan's original scope was over-scoped:
> - **HIGH**: EBS volumes on the instance (device, size, type, IOPS/throughput, encryption — read-only; attach/detach/create-snapshot as confirmation-gated mutations) — new **Storage** main tab; Security groups attached (read-only list of inbound/outbound rules; rule editing deferred, gate hard behind confirmation if added later) — new **Security** tab; Network interfaces/IPs (ENI id, private/public/IPv6 IP, subnet, VPC) folded into **Config**; IAM instance profile (attached role name) folded into **Config**; Change instance type (stop→modify→start) added to the `m` actions menu; CloudWatch alarms tied to the instance (not just raw numbers) surfaced on the **Status** tab; Auto Scaling Group membership (name, desired/min/max) shown on **Config** when applicable, with a manual scale action on the `m` menu; Termination protection toggle added next to Start/Stop/Reboot/Terminate on the `m` menu.
> - **MEDIUM**: AMI creation from instance (Actions > Image > Create image, `m` menu); EBS snapshots list + create-from-volume (under the new Storage tab); Elastic IP associate/disassociate (`m` menu); User data view always, edit only while stopped (`m` menu); EC2 Instance Connect as an alternative connect path alongside SSM (useful when the SSM agent isn't installed); console output/instance screenshot (read-only, boot/hang diagnostics) added to **Status**.
> - Dropped (LOW, provisioning/niche): key pairs list, launch templates, placement groups, spot requests/fleet, dedicated hosts, hibernation config, Get Windows password, Reserved Instances/Savings Plans (FinOps, not day-to-day ops).

### 2.12 S3 panel ([4])
✅ APPROVED 2026-07-07 (revised: added AWS console parity items, see below)

**File:** `ui/s3_panel.go` (new)

`SideListPanel[*awsapp.Bucket]` via `ListBuckets`. Main tabs: **Config** (`GetBucketVersioning`, `GetBucketRegion`, `GetBucketSize` — size is expensive/slow, render "computing…" then update via task), **Objects** (`ListObjects` first page, prefix-drill deferred), **Policy** (`GetBucketPolicy` pretty-printed JSON).

Menu (`m`): presigned URL for selected object (deferred if Objects tab drill deferred — see §5). No bucket create/delete in v1 (destructive, low TUI value).

> Revised 2026-07-07: AWS console feature-parity additions (research against the S3 console/docs), none of the plan's original scope was over-scoped:
> - **HIGH**: Prefix/folder drill-down for the **Objects** tab — this supersedes the v1 "first-page only" deferral from §5; without it the tab barely works on real buckets, so it's pulled into v1 now (closes that open question as YES). Object download (single most common "pull that file" action). Storage class column in Objects (already free in the `ListObjectsV2` response). Block Public Access settings display (bucket's 4 flags + account level) on **Config** — the top security check an SRE runs on a bucket. Object versions list + restore (when versioning is on) — read-only list, restore is a confirmation-gated mutation; common incident-recovery need.
> - **MEDIUM**: Event notifications (Lambda/SQS/SNS triggers) display; multipart uploads list + abort (cleans up stuck-upload storage cost); server-side encryption display (SSE-S3/KMS, bucket default + per-object); Object Lock/legal hold display; server access logging config display; tags (bucket + object); lifecycle rules summary; replication rules summary (CRR/SRR).
> - Dropped (LOW, provisioning/niche): object upload, CORS config, static website hosting config, access points, Transfer Acceleration/Requester Pays flags.

### 2.13 EKS panel ([5])
✅ APPROVED 2026-07-07 (revised: added AWS console parity items, see below)

**File:** `ui/eks_panel.go` (new)

`SideListPanel[*awsapp.EKSCluster]` via `ListEKSClusters` — NOTE upstream-of-us problem: this method fans out N+1 (details + node counts per cluster). Acceptable for v1 (cluster counts are small); the panel loader runs it in a task so it's cancelable.

Main tabs: **Config** (`GetEKSClusterDetails`), **Node groups** (`ListNodeGroups` + `GetNodeGroupDetails` on demand), **Addons** (`ListAddons`).

Menu (`m`): "Update kubeconfig" → `UpdateKubeconfig` as subprocess (it shells out to `aws eks update-kubeconfig`; show output in main panel or subprocess mode).

> Revised 2026-07-07: AWS console feature-parity additions (research against the EKS console/docs). All of the following are AWS-API-only (no Kubernetes API client needed), consistent with this plan's AWS-API-only design:
> - **HIGH**: Access entries (IAM→Kubernetes RBAC mapping — `ListAccessEntries`/`DescribeAccessEntry`, confirmation-gated create/delete) — new **Access** main tab, directly answers "who can touch this cluster"; Pod Identity associations list (`ListPodIdentityAssociations`) folded into **Access**; Fargate profiles list+detail (`ListFargateProfiles`/`DescribeFargateProfile`) — same list+detail shape as Node groups, easy parity win; cluster health issues/insights (`cluster.health.issues` + `ListInsights`/`DescribeInsight`) surfaced on **Config** — the "surface problems without digging" signal an ops TUI should lead with.
> - **MEDIUM-HIGH**: Networking config display (VPC, subnets, security groups, endpoint public/private access, allowed CIDRs) on **Config** — already in the `DescribeCluster` payload, cheap.
> - **MEDIUM**: Control-plane log types enabled display (api/audit/authenticator/controllerManager/scheduler) on **Config**; cluster version upgrade as a guarded, multi-step confirmed action (high blast-radius, treat like Terminate); CloudWatch Container Insights cross-link (`apps/aws/cloudwatch.go` already exists, this is a cross-link not new plumbing); IRSA candidate-role listing via IAM (partial — can list roles with the OIDC trust policy, but confirming which ServiceAccount actually uses one needs the Kubernetes API, out of scope).
> - Confirmed correctly deferred (per §5, unchanged): Workloads/Resources tab (pods, deployments) needs Kubernetes RBAC via an access entry even with `eks:AccessKubernetesApi`, genuinely a v2 concern.

### 2.14 ECR panel ([6])
✅ APPROVED 2026-07-07

**File:** `ui/ecr_panel.go` (new)

Upgrade from old UI: use `ListECRRepositoriesDetailed` (rich `ECRRepository`), not the string list. Main tabs: **Config** (repo settings, URI), **Images** (`ListECRImages` — tag, digest short, size, pushed-at), **Scan** (`GetECRImageScan` for best tag via existing `chooseBestTag`).

**AWS console feature-parity additions (2026-07-07 research against the ECR console/docs):**
- **HIGH**: Lifecycle policies — view active rules on **Config** now; create/edit + dry-run "preview" as a confirmation-gated action (the #1 ops task: cleaning up storage/cost). Delete image / delete repository (confirmation-gated, force-delete confirmation if the repo is non-empty) on the `m` menu. Scan detail depth — the **Scan** tab must surface Inspector-specific fields (CVSS score, fixable vs not, package path), not just a vulnerability count; scan triage is a core SRE workflow.
- **MEDIUM**: Repository policy / cross-account pull permissions — read-only display on **Config** for auditing who can pull; edit is a mutating stretch goal. Image tag immutability toggle — display in **Config** (cheap, same tab), toggle is mutating. Scan-on-push toggle — display in **Config**, toggle is mutating.
- Dropped (LOW, one-time-setup/niche): replication configuration status, pull-through cache rules, repository creation templates, ECR Public gallery repositories.

### 2.15 Secrets panel ([7])
✅ APPROVED 2026-07-07

**File:** `ui/secrets_panel.go` (new)

`SideListPanel[*awsapp.SecretSummary]` via `ListSecrets`. Main tabs: **Config** (`GetSecretDetails` — metadata, rotation, versions, replication, tags; NEVER the value) and **Value** — masked placeholder + hint `press v to reveal`; `v` triggers lazy `GetSecretValueString` (pretty JSON if parseable) via task, `v` again re-masks. Leaving the item (selection change ⇒ new ObjectKey) always re-masks and drops the cached plaintext. This preserves the CloudTrail-noise design point.

**AWS console feature-parity additions (2026-07-07 research against the Secrets Manager console/docs), none touch the secret value:**
- **HIGH**: Manual rotation trigger ("Rotate secret immediately", confirmation-gated, `RotateSecret`) on the `m` menu. Delete secret with recovery window (7–30 days, confirmation-gated) on the `m` menu. Restore/cancel pending deletion — must ship paired with delete, otherwise delete is a one-way door in the TUI. Version staging labels (AWSCURRENT/AWSPENDING/AWSPREVIOUS with version IDs + dates) added to the **Config** tab's versions list — metadata only, no `GetSecretValue`. Resource policy view (cross-account access, `GetResourcePolicy`) on **Config** — common source of "why can't service X read this secret" incidents. KMS key shown (which CMK encrypts the secret, from `DescribeSecret`) on **Config**.
- **MEDIUM**: List-level filter to show deleted/scheduled-for-deletion secrets. Resource policy edit — raw-JSON editor; consider read-only + "open in console" link for v1 instead of an in-TUI editor, since AWS itself runs policy validation on save. Replication add/remove region. Rotation configuration edit (schedule/window/Lambda).
- Explicitly **not** adding: edit/update secret value in-TUI (directly conflicts with the CloudTrail-noise principle — funnel to `aws secretsmanager put-secret-value` or a console link instead); KMS key change (rare, IaC concern); tags edit (low value, deferred).

### 2.16 `ui/presentation/`: display-string functions
✅ APPROVED 2026-07-07

**Files:** `ui/presentation/*.go` (new)

Upstream pattern (`pkg/gui/presentation/`): pure functions `GetInstanceDisplayStrings(*Instance) []string`, `GetBucketDisplayStrings`, etc. — one per panel, returning table cells with `fatih/color` coloring. Pure functions ⇒ unit-testable without gocui (§2.20).

Polish conventions to replicate (see upstream `presentation/containers.go`):
- First cell = colored status indicator with three configurable styles (`gui.statusStyle: icon|short|long`, like upstream's `ContainerStatusHealthStyle`). AWS mapping:

  | state | icon | short | color |
  |---|---|---|---|
  | running/ACTIVE/available | `▶` | R | green |
  | stopped/INACTIVE | `⨯` | X | red |
  | pending/PROVISIONING/CREATING | `⟳` | P | yellow |
  | stopping/DRAINING/DELETING | `−` | S | yellow |
  | failed/UNHEALTHY | `!` | F | red |

- Secondary info gets stable accent colors per column type (upstream: ports yellow, image magenta) — lazyaws: instance type / task-def revision yellow, IDs magenta, ages/dates default dim. Consistency across panels matters more than the exact hues.
- Sort values so rows don't jitter between refreshes (upstream sorts port strings for determinism) — sort tags, container lists, anything set-ordered before joining.
- Table alignment: `RenderTable` pads columns to the max *decolorised* width (ANSI codes must not count toward width) — port `getPadWidths`/`Decolorise` behavior from `pkg/utils/utils.go:147`.

### 2.17 Refresh strategy
✅ APPROVED 2026-07-07 (covers §2.17–2.18)

**Where:** `ui/gui.go` (`refresh()`), per-panel reload funcs

No docker-event-stream equivalent; polling AWS APIs continuously costs money/rate-limits. Strategy:

- Full `refresh()` on startup and after profile switch: reload all panels concurrently (goroutine per panel, upstream `gui.go:298` style), each guarded by gen check.
- `R` (global) and `r` (focused panel) manual refresh.
- Auto-refresh ONLY where it earns its keep, via config: ECS tasks/logs (`NewTickerTask` 5s while visible), EC2 instance status when Status/Metrics tab visible (10s). Everything else manual.
- 50ms render throttle port for burst updates.

### 2.18 Config: user config file + flags

**Files:** `config/config.go` (extend), `config/user_config.go` (new)

Keep `-region`, `-version`; add `-debug`. Add lazydocker-style YAML at `~/.config/lazyaws/config.yml` (respect `XDG_CONFIG_HOME`), subset of upstream `UserConfig` — only what the ported code reads:

```yaml
gui:
  scrollHeight: 2
  sidePanelWidth: 0.333
  screenMode: normal      # normal|half|fullscreen
  border: rounded          # rounded|single|double|hidden
  expandFocusedSidePanel: false
  ignoreMouseEvents: false
  showBottomLine: true
  theme:
    activeBorderColor: [green, bold]
    inactiveBorderColor: [default]
    selectedLineBgColor: [blue]
confirmOnQuit: false
refresh:
  ecsLogsSeconds: 5
  ec2StatusSeconds: 10
```

Parse with `gopkg.in/yaml.v3`, zero-value = defaults above, missing file = fine. `o` in options menu opens it in `$EDITOR` (subprocess), upstream `editFile` style.

### 2.19 Bootstrap: main.go + app wiring, delete old UI
✅ APPROVED 2026-07-07

**Files:** `main.go` (touch), `ui/app.go` → deleted along with `ui/components.go`, `ui/tabs.go`, `ui/footer.go`, `ui/styles.go`, `ui/services.go` (loaders that survive move into panel files / `ui/presentation`), all `ui/testdata/*.golden`

`main.go` stays ~15 lines: `config.Load()` → version print or `ui.Run(cfg)`. `ui.Run`: load user config, build `*awsapp.Client` (`NewClient`, 3s budget — non-fatal on failure: UI starts with "no credentials" state and profile panel focused so the user can pick a profile), `NewGui(...)`, `gui.Run()`. Keep old behavior: credential failure is a state, not a crash.

### 2.20 Tests
✅ APPROVED 2026-07-07

**Files:** `ui/presentation/*_test.go`, `ui/panels/filtered_list_test.go` (port upstream's, 183 lines), `ui/ecs_drill_test.go`, `ui/profile_switch_test.go`, plus keep all `apps/aws/*_test.go` untouched

The Bubble Tea golden-gallery approach dies with Bubble Tea (View() purity is gone). Replacement layers:
1. **Presentation goldens**: `GetXDisplayStrings` outputs per fake fixture — cheap, stable, covers the "what does a row look like" concern.
2. **Panel-logic unit tests**: `FilteredList` filter/sort/clamp (port upstream test), ECS drill state machine (enter/esc level transitions, title changes), profile-switch reset + stale-gen drop (re-express old `TestProfileSwitchResetsState` / `TestStaleGenerationMsgsDropped` against new state).
3. **Headless smoke test**: gocui fork supports `NewGuiOpts{Headless: true}` (upstream uses it for `SetupFakeGui`, `gui.go:498`) — one test that builds the full Gui, creates views, sets panels, binds keys, asserts no panic and all 7 side panels exist. Catches wiring rot.

Old scenario catalogue's fake-data builders are worth salvaging into fixtures for layer 1–2.

### 2.21 Polish-parity checklist
✅ APPROVED 2026-07-07

**Where:** acceptance criteria for stages 2–6 of §3; each item cites the upstream file that defines the behavior

The difference between "works" and "feels like lazydocker" is this list. Opus must verify each against the reference clone before calling a stage done:

**Focus & navigation** (`focus.go`, `view_helpers.go`):
- `ViewStack` push rules: pushing a side panel clears the whole stack; pushing any non-filter view first pops all popups; re-pushing an existing view moves it to top. `returnFocus` = go to stack[-2]. Mutex-guarded.
- Focus change re-renders options bar AND triggers `newLineFocused` (re-select current item → main panel refresh check).
- Only the focused view gets `Highlight = true`; main view never highlights its cursor line (`layout.go:27-33`, `focus.go` main case).
- Panel cycling: left/right arrows wrap around the visible side panels (skip hidden); `resetMainView()` on every panel change clears `ObjectKey` so main always re-renders.
- Focused list keeps its selection visible after resize (`focusPointInView` on every layout pass); `FocusY` scrolls origin so selected line stays in window.

**Main panel** (`main_panel.go`):
- PgUp/PgDn/ctrl-u/ctrl-d scroll by `scrollHeight` config; scrolling up disables autoscroll; `End` re-enables autoscroll (critical for log tails), `Home` jumps to top; left/right horizontal scroll bounded by longest line.
- `enter` on a list panel focuses main (sets `ParentView`); `esc` returns. Clicking main does the same.
- Clicking a main-panel tab switches that tab (`onMainTabClick` → `SetMainTabIndex` + re-select).
- `ScrollPastBottom` behavior configurable.

**Popups** (`confirmation_panel.go`, `menu_panel.go`):
- Centered, half-screen wide, height = wrapped message height; re-measured on every rerender (`resizePopupPanel` runs from the layout loop each frame, so popups survive terminal resize).
- Confirmation: `enter`/`y` confirm, `esc`/`n` cancel; keybindings deleted on close; opening a new popup closes any existing one.
- Error panel = confirmation with red message and no handlers. NEVER echo user prompt content into error messages (upstream comment warns: may contain secrets — doubly true for us).
- Menu: built on `SideListPanel[*MenuItem]`, auto-appends a Cancel item, pads `LabelColumns` to uniform column count, `OpensMenu` items get styled label; filter disabled in menu.

**Filtering** (`filtering.go`):
- `/` only works on filterable panels; typing re-filters live on every keystroke (editor wrapper calls `RerenderList`), `enter` commits (keeps filter, returns focus to list), `esc` clears + restores full list; switching focus away from the filtered panel auto-clears the filter (`switchFocus` checks stack membership).
- Filter matches substring across ALL table cells (decolorised).
- Bottom line swaps `options`+`information` for `filterPrefix`+`filter` boxes while active (`arrangement.go:102`).

**Rendering discipline** (`view_helpers.go`, `gui.go`):
- `renderString` resets origin+cursor (new content); `reRenderString` preserves origin (same content updated — log tails, ticking stats). Using the wrong one causes scroll-jump bugs.
- All view writes go through `g.Update` (thread-safe); background tasks NEVER touch views directly.
- 50ms refresh throttle for burst events; `reRenderMain` ticker (30ms) only repaints when the view is tainted.
- BOM-strip + linefeed normalization on all content (`cleanString`) — AWS API strings occasionally carry `\r\n`.

**Mouse**: click focuses + selects (clamped to item count, popup-guard: clicks outside a focused popup are ignored), wheel scrolls, tab clicks switch tabs, disable-able via config.

**Scale check**: upstream registers ~86 bindings, ~51 with descriptions feeding the options bar. Port count should land in the same ballpark once per-panel actions are in — if the table is much smaller, hints/mouse/scroll parity is probably missing.

## 3. Order of landing

Single repo, but land as reviewable stages (each compiles + `make lint test` green):

1. §2.1 deps + §2.3 tasks + §2.4 panels + §2.16 presentation skeleton — pure library code, unit-tested, no UI wiring.
2. §2.5–2.8 gui core with ONLY the profile panel (§2.9) and a stub main tab — app boots, looks like lazydocker with one panel, profile switch works. Old `ui/` deleted in this step (§2.19); branch keeps history.
3. §2.10 ECS (the hardest panel — drill + logs ticker).
4. §2.11 EC2 incl. subprocess machinery.
5. §2.12–2.15 S3, EKS, ECR, Secrets (mechanical repetition of the pattern by now).
6. §2.17 refresh polish + §2.18 user config + §2.2 credits + §2.20 remaining tests + README keybinding table update.

## 4. Risk surface

- **gocui fork API drift** — lazydocker pins a 2024 commit; the fork moves with lazygit's needs. Pin whatever lazydocker's current go.mod pins; do not chase master.
- **AWS latency ≠ docker-socket latency.** Docker calls are ~ms, AWS calls are 100ms–seconds. Every main-tab `Render` MUST run through TaskManager (cancelable) and show waiting status; a synchronous call anywhere in a handler freezes the whole event loop. This is the #1 way the port can go wrong.
- **Rate limits / cost from over-refresh** — mitigated by §2.17 (manual-first refresh); resist the temptation to `goEvery` everything like upstream does.
- **Profile-switch races** — gen counter must be checked in EVERY async completion, not just panel loads (also detail tabs, log tickers). Old test suite encodes this; port those tests first, not last.
- **Subprocess suspend/resume** (SSM, editor, kubeconfig) — terminal state corruption if gocui suspend isn't paired correctly with `PauseBackgroundThreads`; test manually on darwin + linux terms.
- **7 side panels vs terminal height** — upstream squashed-mode (< 28 rows) handles it, but with 7 panels the threshold math changes; verify at 80×24, the minimum the old UI guaranteed.
- **Secret value in memory** — keep plaintext only in the task-render scope, never in panel item state; re-mask on selection change (§2.15).

## 5. Open questions
✅ APPROVED 2026-07-07

- ~~S3 object browsing depth: v1 ships first-page object list only. In-panel prefix drill (like ECS drill) later?~~ **Resolved 2026-07-07** (§2.12 revision): prefix/folder drill-down for Objects is pulled into v1 now, not deferred — real S3 buckets barely browse without it.
- ~~ECS exec (`aws ecs execute-command`) as subprocess, like EC2 SSM connect? Backend method doesn't exist yet — new `apps/aws` work, deferred.~~ **Resolved 2026-07-07** (§2.10 revision): folded into v1 as a HIGH-priority parity item. This flips the "deferred" note into a **dependency**: `apps/aws` needs a new method (e.g. `ExecECSTask`) before §2.10's ECS Exec action can ship — track this alongside the panel work, not as a separate future phase.
- CloudWatch metrics as asciigraph sparklines (lazydocker renders container stats graphs) — nice, deferred until plain-text metrics prove insufficient.
- Keep `1`–`7` panel jump keys from old UI (they collide with nothing in lazydocker's scheme, which uses them the same way via `TitlePrefix`) — assumed YES.
- Custom commands config (lazydocker's `customCommands`) — powerful for AWS CLI one-offs, deferred to keep v1 scope sane.
- **New (2026-07-07, from AWS console feature-parity research)**: MEDIUM-priority gaps deferred to a v1.1 backlog rather than dropped outright — see the `> Revised` blocks under §2.10–2.13 and the additions under §2.14–2.15 for the full per-panel list (task-def diff, capacity providers, container instances list, AMI/snapshot creation, ASG scale, EIP assoc, event notifications, object lock, EKS networking/log-type display, cluster version upgrade, ECR repo policy/tag immutability, Secrets resource-policy edit/replication).
