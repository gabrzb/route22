# Route22

A terminal SSH and SFTP client written in Go with Bubble Tea, Bubbles and Lip Gloss. The sidebar lists SSH sessions by alias, when one is set. Each session opens on its own connection screen. When SFTP is open, the Local and Remote panes show folders to browse and transfer between.

## Installing

Download the archive for your system from the GitHub Releases page, check it against `checksums.txt`, extract it and put `route22` (or `route22.exe`) somewhere on your `PATH`. The binaries are static and need nothing else installed.

The binaries are not signed yet. On macOS, Gatekeeper blocks them until you run `xattr -d com.apple.quarantine route22` once. On Windows, SmartScreen may warn the first time; choose **More info** and then **Run anyway**.

## Running

Requires Go 1.26 or later and an interactive terminal on macOS, Linux or Windows. On Windows, use Windows Terminal or another terminal that supports VT sequences.

```sh
go run ./cmd/route22
```

To install it from source, run `go install github.com/gabrzb/route22/cmd/route22@latest`. To build a local binary, use `go build -o route22 ./cmd/route22` (or `go build -o route22.exe ./cmd/route22` on Windows). On launch, a rocket climbs until it leaves the top of the screen. The animation takes about 2.4 seconds. Press `Esc` to skip it.

`route22 --version` prints the version, and `route22 --help` lists the options.

Give a destination to open the app and connect at once, as with `ssh`:

```sh
route22 deploy@example.com
route22 ssh://deploy@example.com:2222
route22 -p 2222 -l deploy -i ~/.ssh/id_deploy example.com
route22 prod            # a saved session or server with the alias prod
```

A session with the same alias, or the same host, port and user, is reused. Otherwise the destination becomes a new saved session. Route22 does not run remote commands, so only one destination is accepted.

`route22 export > servers.json` writes the saved servers as JSON: destination, alias, group, key path, tunnels, environment, startup command and agent forwarding. `route22 import servers.json` (or `-` for the standard input) saves them on another computer, updating a server already saved with the same host, port and user. The file is checked whole before anything is saved. Passwords and passphrases never leave the system keychain, so the file holds none.

## Connections and files

| Shortcut | Action |
| --- | --- |
| `n` | Create a connection |
| `p` | Open saved servers. Type to search by alias, host, user or port, ignoring case and accents. Press `Enter` to load the selected profile, `Delete` to forget it and `Esc` to clear the search or close the list |
| `Tab` / `Shift+Tab` | Select the next or previous session |
| `←` / `→` | Move focus between the sidebar and the session actions |
| `F6` | Switch focus on the session screen or between the SFTP panes |
| `1` / `2` / `3` | Focus Connections, Local or Remote |
| `[` / `]` | Select the previous or next session |
| `F5` | Upload the file selected in the Local pane or download the one selected in Remote |
| `Ctrl+X` | Cancel the file transfer running |
| `s` | Open the first terminal, or resume the open ones, in the main pane |
| `c` | Open another terminal on the session (see [Terminals](#terminals)) |
| `Ctrl+]` | In a terminal, start a terminal command (see [Terminals](#terminals)). `Ctrl+]` `Esc` returns to the session and keeps the terminals open; press `s` to resume them |
| `f` / `Esc` | Open the session's SFTP or return to the session screen |
| `l` | Open a TCP tunnel on the session screen (see [TCP tunnels](#tcp-tunnels)) |
| `e` | Edit the selected session's settings |
| `Delete` in the sidebar | Delete the selected session and its saved profile |
| `x` | Disconnect the selected session and keep its tab |
| `↑` / `↓` | Select an item |
| `Enter` | Open a folder or preview UTF-8 text |
| `←` / `Backspace` | Go up to the parent folder |
| `g` / `r` | Go to another folder / refresh the list |
| `m` | Create a folder |
| `d` / `u` | Download / upload a file or a folder |
| `Space` | Mark the item for an action on several: download, upload or delete them all at once |
| `a` | Change the permissions of a remote item, in octal |
| `E` | Edit a remote file in your local editor; it uploads back when you save a change and close the editor |
| `/` / `S` / `.` | Filter the pane by name / sort by name, size or date / hide or show dotfiles |
| `F2` / `Delete` | Rename / delete an item |
| `t` | Open the theme manager |
| `K` | Open the known hosts: search the keys saved in `~/.ssh/known_hosts` and forget one with `Delete` |
| `o` | Open the preferences: terminal history (100 to 100,000 rows), keepalive interval, automatic reconnection and the lock password |
| `Ctrl+L` | Lock the app, once a lock password is set (outside terminals, where `Ctrl+L` clears the screen) |
| `?` / `q` | Show shortcuts / quit, after confirming. `Ctrl+C` quits at once |

In the sidebar, `●` marks a connected session, `◌` a connection in progress and `○` a disconnected session. Use `↑` and `↓` or click to select a session. Tabs are restored disconnected when the app reopens. Press `Enter` or select **Reconnect** to use an inactive tab's saved details. If needed, the app asks only for the password or passphrase. On a connected tab, `Enter` opens or resumes the SSH terminal over the already authenticated channel. On the session screen, press `→` to focus the actions, use `↑` and `↓`, and press `Enter` to run the selected action. The **Alias** field comes first when creating or editing. Changing only the alias keeps the connection open. Changing the host, port, user or key closes the current connection on save. In the file panes, the mouse selects items and the wheel scrolls the list. Size, modification date and octal permissions appear in columns as the pane width allows, in that order of priority. Dates follow `ls`: the time for the last six months and the year for older dates. In narrow panes, the selected item's size and permissions appear on the details line. A folder's size is the directory entry size reported by the file system.

Connections send a keepalive every 15 seconds and close after three go unanswered, so a connection lost behind a NAT or firewall shows up within a minute instead of at the next key press. `ServerAliveInterval` and `ServerAliveCountMax` in `~/.ssh/config` change both; `ServerAliveInterval 0` turns keepalives off. When a connection drops by itself, the app reconnects after 2, 5, 10 and 30 seconds, up to four attempts, and reopens the tunnel and as many terminals as were open. The terminals start new shells: what ran in them is lost. It stops and says so when it needs a password that is not saved, or when the server's key is unknown. Disconnecting with `x`, or doing anything else with the tab, stops it too.

The shell runs a remote PTY inside the interface and follows the pane as it resizes. The sidebar stays available while the shell is open. The pane interprets common terminal sequences. Full-screen remote applications may need features it does not support.

Downloads suggest the folder open in the Local pane and let you edit the destination before confirming. Uploads keep the local file name, in the folder open in the Remote pane. Transfers copy files or whole folders, and keep an existing destination unless **Replace if it exists** is checked. A folder merges into one that already exists; links and other special files inside it are left out. Files keep their modification time. While a file transfers, it goes to a part file next to its destination, named with `.route22-part` (hidden on the server). If the transfer fails, for example when the connection drops, the part stays, and transferring the same file to the same place again resumes from where it stopped. A transfer that takes longer than half a second shows its progress in the bottom-right corner: the file, a bar with the percentage, the amount copied, the average speed and the time left. You don't have to wait for it to order the next one: while a transfer runs, the Remote pane still moves through its listing, and downloads and uploads join a queue of up to five per session, which runs them in order. Other remote actions, such as opening a folder, wait until the queue is done, since the SFTP channel serves one request at a time. A failed transfer is reported and the queue goes on. `Ctrl+X`, outside the terminal, cancels the transfer running after confirming; a canceled transfer removes its part file, so it starts over next time, and the queue goes on with the next one. Closing SFTP or the connection drops the queue. Previews show up to 64 KiB of text. `E` downloads the file to a private temporary folder and opens it with `$VISUAL` or `$EDITOR` (which may carry arguments, such as `code -w`), or `notepad` on Windows and `vi` elsewhere; Route22 waits for the editor to close. If the file changed, it replaces the remote one; if not, nothing is sent. If the upload fails, the notice says where your edited copy is. A pane's title shows its order, filter and whether dotfiles are hidden; folders always come first. Deleting asks for confirmation; deleting a folder first counts what is in it and says so, then removes it with everything inside. Links are removed, never followed.

In confirmation dialogs, **No** starts selected. Use `←`, `→` or `Tab` to choose a button and `Enter` to run it. You can also click the buttons, or press `Esc` to cancel.

Forms also open over the current screen. Use `Tab` and `Shift+Tab` to move between fields and buttons. The `↑` and `↓` arrows change fields, and `↓` on the last field moves to the submit button. `←` and `→` switch between the buttons when one is focused. **Cancel** and **No** are red in every theme. `Enter` presses the focused button, or submits the form when a field has focus. Buttons and fields also accept clicks: clicking a field focuses it, and clicking **Save password** checks or unchecks it. `Esc` cancels.

## Terminals

A session can open up to 9 terminals over the same SSH connection, each on its own channel, without authenticating again. Tabs at the top of the terminal pane show them by number, and `•` marks a terminal that printed output while it was in the background. Click a tab to show it, or click `+` to open another terminal.

Inside a terminal, the remote program receives every key except `Ctrl+]`, which starts a command. The footer lists the commands while one is pending:

| Keys | Action |
| --- | --- |
| `Ctrl+]` `c` | Open another terminal |
| `Ctrl+]` `n` / `p` (or `→` / `←`) | Show the next / previous terminal |
| `Ctrl+]` `1`…`9` | Show a terminal by its number |
| `Ctrl+]` `x` | Close the terminal, after confirming |
| `Ctrl+]` `[` | Scroll back through the history with `↑ ↓ PgUp PgDn Home`; `Esc` returns to the live screen |
| `Ctrl+]` `/` | Search the history and the screen, ignoring case; `n` / `N` show the older / newer match |
| `Ctrl+]` `s` | Open the snippets: `Enter` runs one, `Tab` types it without running it, `Ctrl+N` saves a new one, `Ctrl+E` edits and `Delete` deletes |
| `Ctrl+]` `l` | Start or stop logging the terminal to a file |
| `Ctrl+]` `b` | Turn broadcast on or off: what you type reaches every open terminal of every connected session |
| `Ctrl+]` `\|` | Show two terminals side by side, opening another if needed, or go back to one |
| `Ctrl+]` `o` | Type into the other terminal of the split; clicking it does the same |
| `Ctrl+]` `Esc` | Return to the session, keeping the terminals open |
| `Ctrl+]` `Ctrl+]` | Send `Ctrl+]` to the remote program |

Each terminal keeps the last 1,000 rows that scrolled off its screen, or as many as **Terminal history** says in the preferences. Scroll back with the mouse wheel or `Ctrl+]` `[`; the tab bar shows how far, the view stays still while new output arrives, and typing returns to the live screen. Full-screen programs such as `vim` and `htop` draw on the alternate screen, which keeps no history, as in any terminal.

Drag the mouse over a terminal to select text; releasing the button copies it, and a double click copies a word. Copying uses OSC 52, so it reaches the clipboard of the terminal Route22 runs in, even through tmux or another SSH session, as long as that terminal allows it (most do; some, such as tmux, need `set-clipboard on`). Remote programs can copy the same way, as `vim` and `tmux` do when they yank, but they can never read the clipboard.

Programs that use the mouse, such as `vim`, `htop` and `mc`, get clicks, drags and the wheel when they ask for them; hold `Shift` to select text instead, as in other terminals.

Logs go to the `logs` folder next to the settings, one file per terminal named after the session and the time. They hold plain text, without colors or control sequences: the rows that scroll off the screen and, when logging stops, the rows still on it. Full-screen programs draw on the alternate screen, which is not logged. While broadcast is on, the tab bar says `BROADCAST`; while a terminal is logged, it says `● REC`.

A session can set variables and a command for its terminals. **Environment** takes `NAME=value` pairs separated by `;`, sent to every terminal along with `SetEnv` and the local variables `SendEnv` names in `~/.ssh/config`; servers accept only the names their `AcceptEnv` allows, and a refused name does not stop the terminal. **Startup command** is typed into the first terminal of each connection, such as `tmux attach || tmux`.

Running `exit` closes only that terminal, and the next one is shown. After the last terminal closes, the session screen returns. Disconnecting closes every terminal. OpenSSH allows 10 sessions per connection by default (`MaxSessions`), and SFTP takes one; if the server refuses another terminal, the notice says so.

## TCP tunnels

Select a session and choose **Open TCP tunnel** or press `l`, then type the tunnel the way `ssh` takes it:

| Tunnel | Like | What it does |
| --- | --- | --- |
| `L 8080:db.internal:5432` | `ssh -L` | Port 8080 here reaches `db.internal:5432` through the server, which resolves the name. |
| `R 9000:localhost:3000` | `ssh -R` | Port 9000 on the server reaches `localhost:3000` from here. |
| `D 1080` | `ssh -D` | Port 1080 here is a SOCKS5 proxy that reaches any host through the server. |

A tunnel listens on loopback only unless it names an address first: `L 0.0.0.0:8080:db:5432`, or `*` for every address. A remote tunnel on an address other than loopback needs `GatewayPorts` on the server. If the session is disconnected, Route22 connects first; otherwise the tunnel uses the existing connection.

A session can keep several tunnels. The `⇢` indicator in the sidebar shows that one is active, and the session screen shows the tunnel, or how many are open. Each tunnel has its own **Close tunnel** action, which frees its port and keeps the SSH session. Tunnels close when the connection drops, the session is disconnected or the app quits, and reconnecting opens them again.

Tunnels that should open with every connection go in the session's **Tunnels** field, separated by `;`, such as `L 8080:localhost:80; D 1080`. `LocalForward`, `RemoteForward` and `DynamicForward` in `~/.ssh/config` open too.

When a server's key differs from the one saved, the connection is refused and a dialog shows the saved key and the new one, with **No** selected. This happens when a server is reinstalled, but also when someone intercepts the connection: check the new key with the server first. **Yes** replaces the saved key in `~/.ssh/known_hosts` and connects again. Keys saved in the system's `known_hosts` are never changed. `K` lists the saved keys; forgetting one keeps the other lines and comments of the file, and the next connection asks again whether to trust the server.

A session's **Group**, such as `Production`, groups the saved servers: grouped servers come first, by group, and the search also matches the group.

With a **Lock password** set in the preferences, the app asks for it when it opens and after `Ctrl+L`, and shows nothing else until it is typed; connections, terminals and transfers keep running behind the lock. Only an Argon2id hash of the password is saved. The lock keeps someone at your keyboard out of Route22, but it does not encrypt anything: saved passwords are protected by the system keychain, and anyone who can use your account can read them there.

## Authentication and preferences

- **Private key**. Fill in the path and, if the key is encrypted, enter its passphrase.
- **Password**. Leave the key field empty and enter the SSH password. It works both for servers that take a plain password and for those that ask for it interactively, such as macOS and servers using PAM.
- **One-time codes and other questions**. When the server asks for more than the password, such as a two-step verification code, Route22 opens a dialog with its questions. The connection waits as long as you need, and nothing typed there is saved.
- **SSH agent and default keys**. Leave both fields empty to use the keys of the agent named by `SSH_AUTH_SOCK`, followed by the host's `IdentityFile` keys from `~/.ssh/config` or, without any, `~/.ssh/id_ed25519`, `id_ecdsa` and `id_rsa`, as OpenSSH does. Keys protected by a passphrase are skipped here; enter one in **Private key** to use it. On Windows, without `SSH_AUTH_SOCK`, the app uses the system's OpenSSH agent (the `ssh-agent` service, on the pipe `\\.\pipe\openssh-ssh-agent`).
- **Agent forwarding**. Check **Forward ssh-agent**, or set `ForwardAgent yes` in `~/.ssh/config`, to let the terminals use your local agent, as `ssh -A` does: `git pull` or `ssh` from the server then sign in with your keys, which never leave your computer. Anyone with root on that server can use your agent while you are connected, so turn it on only for servers you trust. A server that refuses forwarding still opens the terminal.

Route22 reads `~/.ssh/config`, so **Host** can be an alias from it. For each connection, what you type wins, then the config, then OpenSSH's defaults: port 22 and your local user name, so **Port** and **User** may stay empty. It understands `Host` patterns (with `*`, `?` and `!`), `Match` with the `all`, `host`, `originalhost`, `user` and `localuser` criteria (negated with `!`), `Include`, `HostName`, `User`, `Port`, `IdentityFile`, `CertificateFile`, `ProxyJump`, `ProxyCommand`, `ForwardAgent`, `ServerAliveInterval`, `ServerAliveCountMax`, `LocalForward`, `RemoteForward`, `DynamicForward`, `SetEnv` and `SendEnv`, with the `%h`, `%p`, `%r`, `%u`, `%d` tokens and `~`. A `ProxyJump` chain connects through each jump host in turn; their keys are checked like any server's, and they sign in with the agent or their keys. A `ProxyCommand` runs with `/bin/sh -c`, or `cmd.exe` on Windows, and the connection goes through its input and output, as with OpenSSH. Like OpenSSH, `Match` blocks are checked again once `HostName` and `User` are known. A `Match` with a criterion Route22 cannot check, such as `exec`, never applies. A key's certificate is offered before the key itself: the `CertificateFile` ones, then `<key>-cert.pub` next to it. In the saved servers list, `Ctrl+O` saves every host `~/.ssh/config` names without wildcards; their port and user stay empty, so the config keeps providing them.

Server keys are checked against `~/.ssh/known_hosts` and `/etc/ssh/ssh_known_hosts` (`%ProgramData%\ssh\ssh_known_hosts` on Windows). The first time you connect to a server, Route22 shows its key fingerprint and asks whether to trust it. Compare it through a trusted channel, such as the provider's console or the administrator, before choosing **Yes**, which saves the key to `~/.ssh/known_hosts` the way OpenSSH does and connects. **No**, the default, cancels the connection. Like OpenSSH, a server on a port other than 22 is also checked against its host's entry without a port when it has no entry for that port. A changed or revoked key is always refused, with no option to accept it.

The app keeps the terminal background in every theme. Themes color the text, borders and indicators. A stronger border marks the focused pane, and the activity indicator animates only while an operation is running. The footer centers the shortcuts for the focused area. Notices and errors appear in the bottom-right corner of the main pane and disappear after three seconds, except while an operation is running. Press `?` for the full help, or `F1` while editing a form. Press `t` to open the theme manager, which lists the built-in themes, then your own. No theme keeps your terminal's colors; Ocean, Amber, Light, Forest, Ember, Orchid and Graphite each color every part of the interface, and Contrast uses bright, saturated colors for high contrast. Every built-in color keeps a contrast of at least 3:1 on common dark and light backgrounds. Each row shows a strip of the theme's main colors: accent, success, pending, error, folders and special files. Moving through the list with `↑` and `↓` previews each theme on the whole screen. When the pane is wide enough, a card beside the list describes the selected theme and shows it on a sample of the parts the screen may not be showing: terminal tabs, session states, a selected row, files, notices and buttons; in a narrower pane, the description appears above the list. `Enter` uses the selected one, shows a notice with its name and remembers it on later runs; `Esc` goes back to the theme in use. `n` creates a theme as a copy of the selected one, after asking its name. `e` opens the selected theme in the editor; for a built-in theme, it first asks a name for an editable copy. The editor lists every color by group, with a swatch and its value, or the color it inherits from. `Enter` changes a color, with one value for dark terminals and, optionally, another for light ones; `Backspace` makes it inherit again. A color whose contrast with the terminal's background falls below 3:1 shows the ratio as a warning; the 16 ANSI colors and the terminal's own are not measured, since each terminal paints them its own way. Changes preview on the whole screen at once, `s` saves them to the theme's file and `Esc` goes back to the manager, asking first when there are unsaved changes. `r` renames and `Delete` deletes one of your themes, after confirming; the built-in ones cannot be changed. Deleting the theme in use goes back to No theme. Theme files that could not be loaded are listed at the bottom of the manager.

Your own themes are TOML files in `route22/themes/`, next to the settings database, and appear after the built-in ones. Each sets any of the colors below; a color left out takes the one it inherits from, so a theme can be as short as a name and an accent. A value is `#RRGGBB`, `#RGB`, an ANSI index from 0 to 255, which follows your terminal's palette for 0 to 15, or `default` for the terminal's own color. `{ dark = "...", light = "..." }` picks a value for each terminal background. A file with an invalid value, or whose name is already taken, is left out. Keys that name no color are ignored. An optional `description` shows in the theme manager.

```toml
name = "Dusk"
description = "Purple evening light."
accent = { dark = "#BD93F9", light = "#6C3FC4" }
muted = "#6272A4"

[tab]
unread = "#F1FA8C"
```

| Color | Inherits from | Used for |
| --- | --- | --- |
| `text` | the terminal | regular text |
| `muted` | a gray for each background | details, footer descriptions |
| `accent` | the terminal | headings, keys, focus |
| `error` | a red for each background | errors and failed notices |
| `border.normal`, `border.focused` | `muted`, `accent` | pane borders |
| `selection.text`, `selection.background` | `accent`, none | the selected row of a focused list |
| `status.connected`, `status.connecting`, `status.disconnected` | `text` | session states |
| `status.success` | `accent` | notices and the active tunnel |
| `tab.active`, `tab.inactive`, `tab.unread` | `border.focused`, `muted`, `accent` | terminal tabs |
| `button.normal`, `button.danger` | `accent`, `error` | the submit button and Cancel or No |
| `file.directory`, `file.special` | `text` | folders, links and other special files |
| `logo.mark`, `logo.shadow` | `accent`, `muted` | the logo |

The `route22/settings.sqlite` file lives in the user's configuration directory (`os.UserConfigDir`). Settings that earlier versions kept in `ssh-client/` move there on the first start. It stores the theme, the session tabs and the saved profiles with alias, host, port, user and key path. The first time you open the app after updating, previously saved servers appear as inactive tabs. Passwords, passphrases and private key contents stay out of the database. With **Save password** checked, which is the default, the password or passphrase you type goes to the system keychain once the connection succeeds. Unchecking it deletes that server's saved password. The keychain entries live under the `Route22` service: the Keychain on macOS, the Secret Service on Linux through `secret-tool`, or the Credential Manager on Windows, with entries named `Route22:user@host:port`. Press `Space` to check or uncheck the option. The app asks again only when the server or the key rejects the saved password, which is then deleted. Forgetting the server, deleting the session or changing its host, port or user also deletes the saved password. Without `secret-tool` on Linux, the app asks for the password on every connection.

## Structure and checks

[ARCHITECTURE.md](ARCHITECTURE.md) explains how the packages fit together and how events flow.

- `cmd/route22` starts the app.
- `internal/tui` holds the app state, the screen layout and the keyboard and mouse handling.
  - `internal/tui/components` draws what appears on screen: panels, the sidebar, file panes, the session panel, dialogs, the footer, toasts and the launch animation. It receives plain data and never imports `internal/tui`.
  - `internal/tui/theme` defines the themes and the styles derived from them.
  - `internal/tui/shellkeys` turns key presses into the sequences sent to the remote terminal.
  - `internal/tui/filelist` formats size, date and permissions in the file pane columns.
  - `internal/tui/form` holds the state and keyboard handling of forms and confirmations. `internal/tui/components` draws them.
- `internal/remote` handles the SSH transport, the shell and transfers.
- `internal/localfs` reads local folders and files: listings, previews and `~` expansion.
- `internal/sftp` implements the SFTP v3 operations the browser uses.
- `internal/settings` stores profiles and preferences in SQLite.
- `internal/keychain` keeps passwords and passphrases in the system keychain.

```sh
go test ./...
go vet ./...
```

The SFTP integration test uses OpenSSH's `sftp-server` when it is available. Listings are limited to 20,000 entries per folder. If the SFTP server stops responding for 30 seconds, only the SFTP channel closes. The SSH connection, the shell and the tunnels keep running, and SFTP can be opened again from the session screen. A network interruption may leave a hidden temporary file on the server.

The `.github/workflows/ci.yml` workflow runs `go vet`, the build and the tests on Linux, Windows and macOS on every push to `main` and on pull requests. On Linux, it also checks `gofmt` and that `go.mod` and `go.sum` are tidy.

To publish a version, push a tag: `git tag v0.1.0 && git push origin v0.1.0`. The `.github/workflows/release.yml` workflow tests on the three systems, builds static binaries for Linux, macOS and Windows on amd64 and arm64, and publishes them with a `checksums.txt` as a GitHub release. A tag with a hyphen, such as `v0.1.0-beta.1`, becomes a pre-release.

## Security

To report a vulnerability privately, see [SECURITY.md](SECURITY.md).

## License

Route22 is released under the [MIT License](LICENSE). The licenses of the libraries built into it are in [THIRD_PARTY_LICENSES](THIRD_PARTY_LICENSES), which ships with every release; regenerate it with `go run ./tools/thirdparty` after changing dependencies.
