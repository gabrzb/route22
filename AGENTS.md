# AGENTS.md

Guidance for anyone, human or agent, changing this repository.

## Project

Route22 is a terminal SSH and SFTP client written in Go with Bubble Tea,
Bubbles and Lip Gloss. The executable lives in `cmd/route22` and everything
else in `internal/`, one package per concern.

- [README.md](README.md): what the app does and how to run it.
- [docs/GUIDE.md](docs/GUIDE.md): every shortcut and feature.
- [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md): packages, data flow and the rules that
  keep them apart. Read it before moving code between packages.

## Before every commit

```sh
gofmt -l .                  # must print nothing
go vet ./...
go test -race ./...         # needs a C compiler
go run ./tools/thirdparty   # after changing dependencies
go mod tidy                 # go.mod and go.sum must not change
```

User-visible changes get a line under **Unreleased** in `CHANGELOG.md`. A release
moves them to a section named after the tag (`## [0.2.0] - date`), which the
release workflow publishes as the notes; it fails without one.

CI runs the same steps on Linux, Windows and macOS. Code that touches files,
sockets, processes or the keychain needs a build-tagged file per platform
(`*_unix.go`, `*_windows.go`) and has to build with `GOOS` set to each of them.

## Rules of the code

- Only `Update` changes the `Model`. Slow work runs in a `tea.Cmd` that copies
  what it needs and answers with a message carrying the tab's generation, so a
  late reply never revives a closed connection.
- `internal/tui/components` draws and never imports `internal/tui`. Lower
  packages (`sftp`, `localfs`, `terminal`, `settings`, `keychain`) import
  nothing from the project.
- Passwords and passphrases go to the system keychain, never to SQLite, logs or
  error messages. Host key checks are never relaxed.
- Keep the migrations of older installs (`ssh-client/` folder, old columns and
  theme names) until a release says they can go.

## Conventions

- Commit subjects follow Conventional Commits (`feat:`, `fix:`, `refactor:`,
  `docs:`, `test:`, `perf:`, `style:`, `build:`, `ci:`, `chore:`), in the
  imperative and in lower case, with an optional scope such as `feat(remote):`.
- Each change gets its own branch (`feat/…`, `fix/…`, `refactor/…`, `docs/…`),
  merged into `main` with `--no-ff`. Every commit builds and passes the tests.
- Comments explain why, not what. Remove the ones the code already says.
- Tests sit next to the code they cover, in `*_test.go` files. Tests that need
  OpenSSH's `sftp-server` skip when it is not installed.
