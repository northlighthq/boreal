# Windgate

A fast, native SSH client and terminal, written in Go with Gio.

| Folder | What it is |
|---|---|
| `cmd/windgate` | Entry point |
| `internal/core` | Logic, one folder per domain. Never imports the UI |
| `internal/desktop` | The desktop app |
| `internal/common` | Shared UI pieces |
| `internal/platform` | What depends on the operating system |
| `internal/mcp` | MCP server, so an agent can use the saved hosts |
| `libs/vt`, `libs/pty`, `libs/glyphs` | Our libraries. They are developed here and published from here to their own repositories |
| `libs/gio` | Our copy of Gio |

## Rules of this project

- It handles keys, passwords and production servers. Secrets never reach logs, errors or the MCP output.
- Changes to `vt`, `pty` and `glyphs` are made in `libs/`, not in their repositories.
- UI changes come with a before and after screenshot in the pull request, without real hosts or users in it.
- What a user would notice goes under `## Unreleased` in `CHANGELOG.md`. Releases: [docs/releasing.md](docs/releasing.md).

## Check

```sh
go vet ./...
go test ./...
for library in vt pty glyphs; do (cd "libs/$library" && go vet ./... && go test ./...); done
go build -ldflags "-H windowsgui" -o bin/windgate.exe ./cmd/windgate
```

<!-- BEGIN:shared-rules -->

## Shared rules

These rules are the same in every repository. The rest of this file is about this one, and wins if they disagree.

- Reply in the user's language. Everything in the repository is in English: code, docs, commits and pull requests.
- Read the code around a change first and follow how it is already written.
- Do what was asked and nothing else. Mention other problems instead of fixing them on the way.
- Run this repository's checks before calling something done. If one fails or was not run, say so.
- Never commit secrets, real user data, build output or local databases. This applies to tests and screenshots too.
- Ask before deleting data, publishing, releasing, deploying or merging to `main`.

### Code

- Guard clauses and early returns, no `else` after a `return`.
- No comments; names and small functions explain the code.
- Descriptive names, no one-letter variables except the usual short receivers and parameters.
- One domain, one folder. Logic never imports the UI or HTTP.
- No magic strings: constants at the top of the file.
- Validate input where it enters, and never report a failed read as an empty result.
- A bug fix comes with a test that fails without it.

### Git

- Branches `type/short-description`. No direct commits to `main`.
- Commits `type(scope): subject`: English, imperative, at most 72 characters, one line, no body, no signatures and no `Co-Authored-By`.
- Types: `feat`, `fix`, `refactor`, `perf`, `chore`, `docs`, `test`, `style`. The scope is the domain.
- Pull requests say what changes, why, and what to test by hand.

### Go

- `gofmt`, `go vet ./...` and `go test ./...` pass.
- A blank line between a call and its `if err != nil`.
- Errors are wrapped with a prefix, `fmt.Errorf("vault: open: %w", err)`, and compared with `errors.Is`.
- Imports in three groups: standard library, external, this module.
- Small interfaces, declared where they are used.
- Per-OS code goes in `_windows.go`, `_unix.go` files, not in `runtime.GOOS` branches.
- Tests sit next to the code and are named after the behaviour. Anything that parses input has a fuzz test.

<!-- END:shared-rules -->
