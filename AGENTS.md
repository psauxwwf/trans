# AGENTS

## Commands

- `task test` — run `go vet`, `go fmt`, `go fix`, tests, and race tests.
- `task build` — build the static `bin/trans` binary (requires `binutils`).
- `task release VERSION=vX.Y.Z` — build, archive, and publish a GitHub release (requires `gh`).

## Layout

- `cmd/trans/` — CLI wiring, Cobra/Fang command tree, input/output handling.
- `internal/trans/` — Google Translate client, URL building, response parsing, and language list.
- Tests live next to code as `*_test.go` and must not require internet access.

## Conventions

- Use `charm.land/fang/v2` (not legacy `github.com/charmbracelet/fang`).
- Keep `main` thin; business logic belongs in `internal/trans`.
- Pass I/O dependencies explicitly and accept `context.Context` for network calls.
- Update `README.md` and `--help` text when CLI behavior or flags change.
