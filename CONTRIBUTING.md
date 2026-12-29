# Contributing to mz

Thanks for your interest in contributing! `mz` is a small terminal UI for
browsing canteen menus from the [OpenMensa](https://openmensa.org) API,
written in Go with [tview](https://github.com/rivo/tview).

## Getting started

- Build and test locally:

  ```sh
  go build -v ./...
  go test -race ./...
  ```

- The test suite covers meal loading (against a mocked API server) and the
  status bar animation lifecycle. Run it with `-race` — the app's correctness
  rests on its goroutine/channel discipline.
- Before pushing, also run the linters that CI runs:

  ```sh
  gofmt -l .
  go vet ./...
  golangci-lint run ./...
  ```

- Running the app requires an interactive TTY and network access to
  openmensa.org, and it writes `~/.config/mz/config.json` on exit.

## Commit messages

This repository follows the
[Conventional Commits 1.0.0](https://www.conventionalcommits.org/en/v1.0.0/)
specification. Every commit message has the form

```
<type>(<scope>)?: <description>
```

- `description` is written in the imperative mood ("add", not "added"),
  lowercase after the colon, with no trailing period.
- The optional `scope` names the affected area, e.g. `statusbar` or `deps`.
- A breaking change adds `!` after the type/scope and a `BREAKING CHANGE:`
  footer describing the impact.

### Types

| Type        | Used for                                          |
| ----------- | ------------------------------------------------- |
| `feat`      | new user-facing functionality                     |
| `fix`       | bug fixes                                         |
| `refactor`  | code changes that neither fix bugs nor add features |
| `perf`      | performance improvements                          |
| `docs`      | documentation only                                |
| `test`      | adding or correcting tests                        |
| `ci`        | GitHub workflow / CI changes                      |
| `build`     | build system or toolchain changes                 |
| `chore`     | maintenance and housekeeping                      |

Conventions used in this repository:

- Go module dependency bumps: `chore(deps): bump github.com/rivo/tview from 0.41.0 to 0.42.0`
- GitHub Actions dependency bumps: `build(deps): bump actions/checkout from 3 to 4`
- Workflow changes: `ci: update linter workflow`

Merge commits (`Merge pull request #N …`) are exempt from the format.
Pull request titles should follow the same convention so they stay readable
in the history.
