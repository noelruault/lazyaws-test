# lazydocker-tui lessons

Durable lessons only (working gate invocations, repo gotchas, dead ends) — read at the start of every cycle, append one short bullet when a cycle earns one. Not a changelog; `built.md` already has that.

- The branch started with a large uncommitted WIP pile (module rename, sso.go removal, new apps/aws + tests) that gated green but bled into every commit. Committed it once as a green baseline (6ea06bc) so cycles start from a clean tree; `git status` should be clean at the start of a cycle now.
- s1-deps-gocui can't remove bubbletea/lipgloss while old `ui/*.go` still imports them (breaks `go build`, gate red). Split into `s1-deps-gocuia` (add fork stack — done) and `s1-deps-gocuib` (remove, must land with/after `s2-bootstrap-delete-old-ui`). General rule: a go.mod dep can only be removed once its last importer is gone.
- lazycore's `pkg/utils` only has Clamp/Min/Max/GetLazyRootDirectory — RenderTable, WithPadding, Decolorise, FormatMap etc. live in lazydocker's OWN `pkg/utils`, not lazycore. So s2-gui-focus-viewhelpers' "check lazycore first, port only what's missing" resolves to: those all need porting. RenderTable+WithPadding+Decolorise already landed in `ui/utils` with s1-panels-sidelist (RerenderList needs them); s2 should port the remainder.
