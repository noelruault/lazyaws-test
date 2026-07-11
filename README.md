# lazyaws

lazyaws is a terminal UI for browsing AWS resources, in the spirit of lazygit and k9s: tabs for each service, keyboard-driven navigation, and drill-down views that stay out of your way.

> Early development. Expect rough edges, missing services, and breaking changes.

## Install

- `go install github.com/noelruault/lazyaws@latest`
- Or clone the repo and run `make build`, which builds `./lazyaws` with the version stamped from `git describe`.

## Prerequisites

- AWS credentials configured locally. Profiles are read from `~/.aws/config`, and the `AWS_PROFILE` environment variable is respected on startup. You can also switch profiles from the Accounts tab.
- The region comes from `AWS_REGION`, or pass `-region <region>` to override it.
- lazyaws caches temporary AWS session credentials in plaintext at `~/.lazyaws/session` (0600) to speed startup; expired or near-expiry entries are ignored, explicit `AWS_ACCESS_KEY_ID` env credentials bypass the cache, delete the file to clear it, and exclude `~/.lazyaws` from dotfile syncers and backups.
- `-version` prints the build version and exits.
- `-debug` logs to `~/.lazyaws/debug.log` instead of discarding log output (gocui owns the terminal, so debug logs never print to the screen).

## Configuration

lazyaws reads an optional YAML file at `~/.config/lazyaws/config.yml` (respects `$XDG_CONFIG_HOME`), all keys optional:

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

Press `o` to open the file in `$VISUAL`/`$EDITOR` (falls back to `vi`).

## Keybindings

| Key | Action |
| --- | --- |
| `1`-`7` | Jump to a tab (Accounts, ECS, ECR, EKS, EC2, S3, Secrets) |
| `←`/`→` or `Ctrl+B`/`Ctrl+F` | Previous/next tab. On ECS, `←` first closes the logs overlay or goes up one drill level |
| `↑`/`↓` or `k`/`j` | Move the list cursor. On Accounts, moves the profile selection. In the ECS logs overlay, scrolls the logs |
| `Enter` | Accounts: switch to the selected profile. ECS: drill into the selected cluster or service. Secrets: open the secret detail pane |
| `Esc`/`Backspace`/`h` | Close an open detail pane or logs overlay, otherwise go up one ECS level. Never quits |
| `Tab`/`Shift+Tab` | Cycle the ECS detail tabs (Services, Tasks, Tags) |
| `l` | ECS task list: open the CloudWatch logs overlay for the selected task |
| `PgUp`/`PgDn` | Scroll the ECS logs overlay by a page |
| `v` | Secrets detail pane: reveal or hide the secret value |
| `r` | Refresh the active tab (drops its cache and reloads) |
| `q` or `Ctrl+C` | Quit |

## Services

- Accounts: caller identity (account ID, region) and the profile list from `~/.aws/config`; `Enter` switches the active profile and reloads all tabs.
- ECS: clusters, then services, then tasks, as a stacked drill-down; detail tabs show service deployments, health, load balancers and events, task containers, configuration and networking, and cluster tags; `l` opens task logs from CloudWatch.
- EC2: instances with state and public or private IP.
- ECR: repositories.
- EKS: clusters with status and node count.
- S3: buckets with creation date.
- Secrets Manager: secrets list, plus a detail pane with metadata, rotation, replication and versions; the value stays masked until revealed with `v`.

## Credits

UI design and architecture ported from [lazydocker](https://github.com/jesseduffield/lazydocker) by Jesse Duffield, MIT licensed.
