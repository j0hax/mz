# AGENTS.md

`mz` is a terminal UI (tview/tcell) canteen/menus browser for the OpenMensa
API. Single Go module `github.com/j0hax/mz`, Go 1.27 language level.

## Commands

- CI runs on push/PR to `main`: golangci-lint (v2, default linters, no
  `.golangci.yml`), then `go build -v ./...` then `go test -v ./...`
- Tests: `app/loader_test.go` (meal loading against a mocked API server) and
  `app/statusbar/` (animation lifecycle). Run `go test -race ./...` — the
  app's correctness rests on its goroutine/channel discipline.
- Lint is enforced via super-linter on changed files (Go is linted by
  golangci-lint in the Go workflow instead — super-linter v7's bundled
  golangci-lint cannot load a module targeting Go ≥ 1.24): run `gofmt -l .`,
  `go vet ./...` and `golangci-lint run ./...` before pushing. JSCPD
  (super-linter) fails on any duplicated code, threshold 0.
- `go.mod`'s `go` directive is the single source for the Go version: all
  workflows (`go.yml`, `release.yml`) set up Go with
  `go-version-file: 'go.mod'`. Bump the version there, not in workflows.

## Commits

- Commit messages follow the [Conventional Commits 1.0.0](https://www.conventionalcommits.org/en/v1.0.0/)
  specification: `<type>(<scope>)?: <description>` — imperative mood, lowercase
  after the colon, no trailing period. The whole history was rewritten to
  this style; keep new commits conforming.
- Types used in this repo: `feat`, `fix`, `refactor`, `perf`, `docs`, `test`,
  `ci`, `build`, `chore`. Dependency bumps use `chore(deps):` for Go modules
  and `build(deps):` for GitHub Actions; `ci:` is for workflow changes.
- Merge commits ("Merge pull request #N …") are exempt from the format.

## Running the app

- `go run . [CANTEEN NAME]` requires an interactive TTY and network access
  to openmensa.org; it cannot be smoke-tested in a non-interactive shell.
- Running has side effects: it creates `~/.config/mz/` on startup
  (`config.LoadConfig()` at package-var init in `main.go`) and writes
  `~/.config/mz/config.json` on exit (`defer cfg.Save()`).

## Layout

- `main.go` — flags (`-r` reset, `-v` version), then `app.StartApp(cfg, version)`.
- `app/` — the whole TUI. Primitives (`mensaList`, `calendar`, `menuList`,
  `infoTable`) are package-level vars shared across files: `app.go` (wiring),
  `setup.go` (layout), `keybinds.go`, `listeners.go` (selection callbacks),
  `helpers.go` (network loads).
- `app/statusbar/` — custom tview primitive with its own mutex/channel. Load
  errors are shown via `ShowError` (no modal); an epoch counter discards
  updates from superseded animations so they cannot overwrite newer state.
- `config/` — JSON save-state (only the last-viewed canteen).
- Background goroutines load data via the shared `client` (v2 service API of
  `github.com/j0hax/go-openmensa/v2`): `client.Canteens.Iterate` streams the
  canteen list lazily, `client.Meals.Upcoming` yields one menu per day. Every
  call takes a `context.Context`; each load is bounded by a 30 s timeout. All
  UI updates from goroutines must go through `app.QueueUpdate`/`QueueEvent`,
  and all shared state (`availMenus`, `canteens`, `cfg`) is only touched on
  the application's goroutine.
- Canteen selection uses a latest-wins slot (`mensaSel` + `mensaKick`), not a
  queue: `mensaSelected` stores the selection and wakes `mealLoader`, which
  cancels the fetch in flight (`loadCancel`) when superseded. Never block
  inside a tview event handler — `QueueUpdate` from a handler deadlocks.

## Releases

- Pushing a tag triggers goreleaser with `CGO_ENABLED=0` and no
  `.goreleaser.yml` (goreleaser defaults). `version`/`commit`/`date` in
  `main.go` are set via default ldflags — renaming them breaks `mz -v`.
