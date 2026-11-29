# Route22 architecture

Route22 is a terminal SSH and SFTP client written in Go. This document explains how the code is divided, how data flows through it and which rules keep that division in place. What the app does for the user is in the [README](README.md) and the [guide](docs/GUIDE.md).

## Overview

```mermaid
graph TD
    cmd[cmd/route22] --> tui
    cmd --> settings
    cmd --> keychain
    cmd --> profile

    tui[internal/tui] --> remote
    tui --> localfs
    tui --> settings
    tui --> profile[internal/profile]
    tui --> lockpass[internal/lockpass]
    tui --> terminal
    tui --> components[tui/components]
    tui --> form[tui/form]
    tui --> theme[tui/theme]
    tui --> shellkeys[tui/shellkeys]
    tui --> filelist[tui/filelist]

    components --> form
    components --> theme
    components --> filelist
    form --> theme

    remote[internal/remote] --> sftp[internal/sftp]
    remote --> localfs[internal/localfs]
    filelist --> sftp
    filelist --> profile
    profile --> remote
    profile --> settings
```

Arrows are imports. The graph has no cycles, and lower packages know nothing about the ones above them: `sftp`, `localfs`, `terminal`, `settings`, `keychain` and `lockpass` import nothing from the project.

## Packages

| Package | Responsibility | Does not |
| --- | --- | --- |
| `cmd/route22` | Reads the command line (`--version`, `--help`), checks for an interactive terminal, opens `settings` and starts the Bubble Tea program. | Hold application logic. |
| `internal/tui` | Holds the app state (`Model`) and the tabs, handles keyboard and mouse, decides what each screen shows and starts background work. | Draw components or speak SSH directly. |
| `internal/tui/components` | Draws panels, the sidebar, file panes, dialogs, the footer, toasts and the launch animation. Takes plain data and the palette and returns text or Lip Gloss layers. | Import `internal/tui` or keep state. |
| `internal/tui/form` | State and keys of forms and confirmations: fields, checkbox, buttons, focus and submit. | Draw; `components.FormBody` and `components.Dialog` do that. |
| `internal/tui/theme` | Color tokens, built-in themes, reading and writing the user's TOML themes, and the contrast check. | Know anything about the screen. |
| `internal/tui/shellkeys` | Turns a Bubble Tea key into the bytes the remote terminal expects. | |
| `internal/tui/filelist` | Filters and sorts the file pane listings and formats their size, date and permission columns. | |
| `internal/remote` | SSH transport: resolves `~/.ssh/config`, verifies the server key, authenticates, goes through `ProxyJump`, opens shells, tunnels and the SFTP channel, downloads and uploads. | Touch local files on its own; it uses `localfs`. |
| `internal/sftp` | Minimal SFTP v3 client: only the operations the browser uses, with reads and writes in flight in parallel. | Allow concurrent use: callers serialize operations. |
| `internal/localfs` | Local file access: listing folders, opening regular files only, text previews, `~` expansion and the local editor command (`$VISUAL`, `$EDITOR` or the system's). | |
| `internal/terminal` | Terminal emulator: interprets the remote shell's output into a cell grid and keeps up to a thousand lines of history. | Pass control sequences through to the real terminal. |
| `internal/profile` | Checks and normalizes a `settings.Profile` (host, port, tunnels, variables and startup command) for the form and `route22 import`, names a profile `user@host:port`, and searches saved servers ignoring case and accents. | Save anything; callers use `settings`. |
| `internal/settings` | SQLite persistence: tabs, saved profiles and the chosen theme. | Store passwords. |
| `internal/lockpass` | Creates and checks the Argon2id hash of the lock password. | Store the hash; `tui` saves it in `settings`. |
| `internal/keychain` | Passwords and passphrases in the system vault: Keychain on macOS, `secret-tool` on Linux and Credential Manager on Windows. | |
| `tools/thirdparty` | Generates `THIRD_PARTY_LICENSES` with the license of every module built into the binary. | Ship in the binary. |

## Core concepts

- **Profile** (`settings.Profile`): alias, host, port, user and key path. An empty port or user is filled in from `~/.ssh/config` or the defaults at connection time, so the profile follows later changes to the configuration.
- **Tab** (`tui.tab`): the session as the interface shows it. It exists even while disconnected and is persisted as a `settings.Session`.
- **Connection** (`remote.Connection`): the SSH transport of a connected tab. The terminals (up to nine), the SFTP channel and the tunnels share it. Closing one of them leaves the others open; disconnecting the tab closes them all.

## Event flow

`internal/tui` follows the Bubble Tea architecture, derived from Elm:

1. `Update` receives a message (a key, a click, a resize or the result of some work) and changes the `Model`.
2. Slow work, such as connecting, listing a folder, transferring or reading the shell, is returned as a `tea.Cmd`. It runs outside the event loop and answers with a message holding the result.
3. `View` turns the `Model` into text. It only reads the state and hands the data to `components`.

Rules that keep this correct:

- **Only `Update` changes the `Model`.** A `tea.Cmd` captures what it needs in local variables (the connection, the path, the generation number) and never touches the `Model`.
- **Generations discard stale replies.** Every connection attempt gets a new number (`tab.generation`), reset to 0 on disconnect. Every result message carries it, and `Model.find` returns the tab only while it is still current. A late reply from a closed connection therefore never revives the tab.
- **Contexts end the work.** Each connection has its own `context` (`tab.ctx`), canceled on disconnect, which closes the socket, the shells and the tunnels.
- **Automatic reconnection.** A connection that drops on its own records what it had open (`restoreState`) and retries with growing delays (`reconnect.go`). Any user action on the tab cancels the retries, because `connect` and `disconnect` clear `tab.reconnect`.
- **One SFTP operation at a time.** `tab.busy` blocks new operations while one runs. Transfers wait in a queue of up to five (`tab.queue`) and run in order.
- **Goroutines talk through channels.** Keyboard-interactive questions (a one-time code, for example) travel from `remote.Dial` to the interface through the `authPrompt` channel, and the answer comes back through another.

### Overlays

Help, the form, snippets, the preview, the theme editor, the theme manager, saved profiles and `known_hosts` are overlays (`overlay.go`). The three searchable lists draw with `components.SearchList`, create their field with `newSearch` and update it with `updateSearch`, which moves the cursor back to the first match when the search changes. The lock screen sits above everything: while `Model.locked` is set, `View`, keyboard and mouse never reach the rest. Their order is defined in one place, `overlayOrder`, and the topmost overlay receives the keyboard. The form shows as a dialog over the panel; the others take the main panel.

## SSH connection

`remote.Dial` goes through these steps:

1. **Resolve the destination** (`resolve.go`, `sshconfig.go`): what the user typed wins, then `~/.ssh/config` (`Host`, `Include`, `HostName`, `User`, `Port`, `IdentityFile`, `ProxyJump`), then OpenSSH's defaults.
2. **Verify the server** (`knownhosts.go`): checks the user's and the system's `known_hosts`. An unknown server yields `UnknownHostError`, and the interface asks before saving its key. A key that differs from the saved one is always refused.
3. **Authenticate** (`client.go`, `interactive.go`): the given key, password, ssh-agent and default keys, plus `keyboard-interactive` questions. `ErrPasswordRequired`, `ErrPassphraseRequired` and `ErrSecretRejected` make the interface ask for the secret.
4. **Reach the server**: directly, through `ProxyCommand` (`proxycommand.go`, using the system shell) or through jumps (`dialJumps`), where each `ProxyJump` is resolved and verified like any other server.
5. **Open SFTP**, unless the connection only serves a tunnel. If the server offers no SFTP, SSH stays usable.
6. **Keep it alive**: a keepalive every `ServerAliveInterval` closes a connection that stops answering, which starts the reconnection.

`~/.ssh/config` is read in `sshconfig.go`: each line becomes an entry of the `Host` or `Match` block it appears in, and `lookupFor` applies the entries that hold in a `matchContext`. As in OpenSSH, `resolveTarget` looks up twice, the second time with the `HostName` and `User` already known.

Typed passwords and passphrases go to the `keychain` only after a successful connection, and only when the user checks **Save password**. A saved password the server rejects is deleted.

## Persisted data

| Where | What |
| --- | --- |
| `<config>/route22/settings.sqlite` | Tables `settings` (chosen theme), `profiles` (saved servers) and `sessions` (tabs). Metadata only. |
| `<config>/route22/themes/*.toml` | Themes the user created. |
| `<config>/route22/logs/*.log` | Plain-text terminal logs, recorded with `Ctrl+]` `l`. |
| Table `snippets` and keys of the `settings` table | Saved commands, preferences and the Argon2id hash of the lock password. |
| System vault, service `Route22` | Passwords and passphrases, named `user@host:port`. |
| `~/.ssh/known_hosts` | Server keys the user confirmed. |

`<config>` is `os.UserConfigDir()`. The migrations of the old `ssh-client/` folder, the `alias` column and the Portuguese theme names keep data from earlier installs. Do not remove them without a transition release.

## Deliberate limits

- Folder listings stop at 20,000 entries, local and remote.
- Previews show at most 64 KiB of UTF-8 text.
- An SFTP reply that takes more than 30 seconds closes only the SFTP channel. SSH, the terminals and the tunnels keep working.
- Opening a shell or an SFTP channel times out after 15 seconds.
- A folder transfer stops at 100,000 entries; terminal history is kept between 100 and 100,000 lines.
- `Match exec` and other criteria Route22 does not evaluate make the block not apply.

## Dependencies

| Module | Use |
| --- | --- |
| `charm.land/bubbletea`, `bubbles`, `lipgloss` | Event loop, text fields and viewport, layout and styles. |
| `github.com/charmbracelet/ultraviolet`, `x/ansi` | Cell grid and ANSI parser of the terminal emulator. |
| `github.com/charmbracelet/x/term` | Detects whether input and output are a terminal. Comes with Bubble Tea. |
| `golang.org/x/crypto/ssh`, `argon2` | SSH protocol, `known_hosts`, the agent and the lock password hash. |
| `golang.org/x/sys` | Credential Manager and the agent pipe on Windows, the `O_NONBLOCK` and `O_DIRECTORY` flags on Unix. |
| `modernc.org/sqlite` | Pure-Go SQLite, which allows static binaries without cgo. It is the heaviest dependency; replacing it with a JSON file would mean migrating existing databases. |
| `github.com/BurntSushi/toml` | Reading the user's themes. |

SFTP uses no external library: `internal/sftp` implements only the subset of SFTP v3 the browser needs, with the reply timeout described above.

## Extending

- **A new action in the interface**: handle the key in `input.go` (or in the screen's `*Key` function), do the work in a `tea.Cmd` that answers with a message whose `id` is the tab's generation, and handle that message in `Model.update`.
- **A new visual element**: write the function in `components`, taking a `theme.Palette` and plain data. `tui` assembles that data.
- **A new color**: add a `theme.Token` in `tokens.go`, after its parent token and next to the others of its group, and the matching field in `Palette`.
- **A new SFTP operation**: implement it in `internal/sftp` and expose it through `remote.Connection` only if it combines several calls.

## Verification

```sh
gofmt -l .
go vet ./...
go test ./...
go run ./tools/thirdparty   # after changing dependencies
```

CI (`.github/workflows/ci.yml`) runs these steps on Linux, Windows and macOS.
