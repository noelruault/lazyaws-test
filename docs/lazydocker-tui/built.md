# lazydocker-tui built ledger

One line per shipped ticket, append-only: `- <id> <sha> — summary`

- s1-deps-gocuia 4f431e1 — add gocui fork stack (gocui@8cd33929, lazycore, fatih/color, samber/lo) at lazydocker-pinned versions; land as // indirect until stage-1 code imports them
- s1-tasks-manager 9e59014 — port TaskManager to ui/tasks/tasks.go (NewTask cancel+await previous w/ taskID staleness, NewTickerTask, Close 3s kill); deadlock.Mutex->sync.Mutex, logrus->slog, i18n dropped; +cancel-previous test
- s1-panels-filteredlist 050d783 — port FilteredList[T] (Filter/Sort/TryGet, RWMutex) + ListPanel[T] (SelectedIdx clamp, next/prev) to ui/panels; gocui/lazycore/color/lo promoted indirect->direct; +clamp test (full filtered_list_test port deferred to s6)
