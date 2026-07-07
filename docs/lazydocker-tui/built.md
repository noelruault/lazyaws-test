# lazydocker-tui built ledger

One line per shipped ticket, append-only: `- <id> <sha> — summary`

- s1-deps-gocuia 4f431e1 — add gocui fork stack (gocui@8cd33929, lazycore, fatih/color, samber/lo) at lazydocker-pinned versions; land as // indirect until stage-1 code imports them
- s1-tasks-manager 9e59014 — port TaskManager to ui/tasks/tasks.go (NewTask cancel+await previous w/ taskID staleness, NewTickerTask, Close 3s kill); deadlock.Mutex->sync.Mutex, logrus->slog, i18n dropped; +cancel-previous test
- s1-panels-filteredlist 050d783 — port FilteredList[T] (Filter/Sort/TryGet, RWMutex) + ListPanel[T] (SelectedIdx clamp, next/prev) to ui/panels; gocui/lazycore/color/lo promoted indirect->direct; +clamp test (full filtered_list_test port deferred to s6)
- s1-panels-sidelist a4187e3 — port SideListPanel[T] (HandleSelect/Click/nav, FilterAndSort, RerenderList) + ContextState[T]/MainTab[T] + ISideListPanel/IGui to ui/panels; go-errors->stdlib, pkg/{tasks,utils}->ui/{tasks,utils}; RenderTable+WithPadding+Decolorise ported early into ui/utils (dependency of RerenderList, s2 utils ticket ports the rest); samber/lo->direct
- s1-presentation-skeleton fa0ff1e — ui/presentation/status.go: StatusStyle(icon|short|long) + normalized statusKind table (▶R/⨯X/⟳P/−S/!F per §2.16) + state-alias map (EC2/ECS/RDS synonyms); StatusCell(raw,style) centralizes state->colour so panels stay dumb; no panel GetXDisplayStrings yet. Ported utils.ColoredString early (dep), re-pinned fatih/color to lazydocker's v1.10.0.
