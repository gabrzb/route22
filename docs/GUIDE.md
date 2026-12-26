# Route22 user guide

Everything Route22 does, section by section. For a quick tour, start with the [README](../README.md). Inside the app, `?` shows every shortcut (`F1` while a form is open).

- [The screen](#the-screen)
- [Sessions and saved servers](#sessions-and-saved-servers)
- [Signing in](#signing-in)
- [~/.ssh/config](#sshconfig)
- [Server keys and known_hosts](#server-keys-and-known_hosts)
- [Staying connected](#staying-connected)
- [Terminals](#terminals)
- [Files (SFTP)](#files-sftp)
- [TCP tunnels](#tcp-tunnels)
- [Command line](#command-line)
- [Preferences and the lock](#preferences-and-the-lock)
- [Themes](#themes)
- [Where things are stored](#where-things-are-stored)
- [All shortcuts](#all-shortcuts)

## The screen

The sidebar on the left lists your sessions; the main pane shows the selected one. `●` marks a connected session, `◌` one connecting and `○` one disconnected; `⇢` means a tunnel is open. Click a session or use `↑` `↓` (or `j` `k`; `PgUp` `PgDn` `Home` `End` jump in any list), and `←` `→` to move between the sidebar and the session's actions.

The footer always shows the shortcuts for where you are, with a **Help** button at the end. Notices appear as toasts in the bottom-right corner and fade after three seconds, or eight for errors, except while work is running. Several stack up, the newest at the bottom. A stronger border marks the focused pane.

Dialogs open over the screen:

- In confirmations, **No** starts selected. `←`, `→` or `Tab` choose a button, `Enter` runs it, `Esc` cancels.
- In forms, `Tab` and `Shift+Tab` move between fields and buttons, `↑` `↓` change fields, and `↓` on the last field reaches the submit button. `Enter` submits from a field.
- Everything also takes clicks. **Cancel** and **No** are red in every theme.

On launch a desert road at dusk opens out of the horizon while a striped sun rises behind the mesas; a race car overtakes you, holds in the middle of the road and speeds off until it vanishes on the horizon, then the scene fades into the Route22 logo, for about 5.6 seconds in all. `Esc` skips it, and the preferences can turn it off. On a dark terminal it is painted in full color, the one moment Route22 paints the terminal's background; on a light one it is drawn in lines, in the theme's colors.

## Sessions and saved servers

Press `n` for a new connection. Only **Host** is required; it may be an alias from `~/.ssh/config`, and **Port** and **User** may stay empty to come from the config or the defaults (port 22 and your local user). The form also takes:

| Field | What it does |
| --- | --- |
| **Alias** | The name shown in the sidebar. Changing only the alias keeps the connection open. |
| **Private key** | A key file; leave it empty to use the agent and your default keys. |
| **Group** | Groups saved servers, such as `Production`. |
| **Forward ssh-agent** | Lets the server use your local agent (see [Signing in](#signing-in)). |
| **Tunnels** | Tunnels to open with every connection, separated by `;` (see [TCP tunnels](#tcp-tunnels)). |
| **Environment** | `NAME=value` pairs separated by `;`, sent to every terminal. |
| **Startup command** | Typed into the first terminal of each connection, such as `tmux attach \|\| tmux`. |
| **Password/passphrase** | Optional; with **Save password** checked it goes to the system keychain once the connection works. |

Sessions are restored, disconnected, when the app reopens. `Enter` or **Reconnect** connects again with the saved details, asking only for a password if one is needed. `e` edits a session; changing the host, port, user or key closes its connection. `x` disconnects and keeps the tab; `Delete` in the sidebar deletes the session and its saved server.

`p` opens the saved servers. Type to search by alias, host, user, port or group, ignoring case and accents; grouped servers come first, by group. `Enter` connects, `Delete` forgets a server (and its saved password), `Esc` clears the search or closes the list, and `Ctrl+O` imports every host `~/.ssh/config` names without wildcards.

## Signing in

- **Private key**: fill in the path and, if the key is encrypted, its passphrase.
- **Password**: leave the key empty and type the password. It works for plain password logins and for servers that ask interactively, such as macOS and PAM.
- **One-time codes and other questions**: when the server asks for more, such as a two-step code, a dialog shows its questions. The connection waits as long as you need, and nothing typed there is saved.
- **SSH agent and default keys**: with both fields empty, Route22 offers the agent's keys (from `SSH_AUTH_SOCK`, or the Windows OpenSSH agent on `\\.\pipe\openssh-ssh-agent`), then the host's `IdentityFile` keys or `~/.ssh/id_ed25519`, `id_ecdsa` and `id_rsa`, as OpenSSH does. Keys with a passphrase are skipped here; type one in **Private key** to use it.
- **Certificates**: a key's certificate is offered before the key: the `CertificateFile` ones, then `<key>-cert.pub` next to it.
- **Agent forwarding**: **Forward ssh-agent**, or `ForwardAgent yes` in `~/.ssh/config`, lets `git pull` or `ssh` on the server sign in with your keys, which never leave your computer. Anyone with root on that server can use your agent while you are connected, so turn it on only for servers you trust.

With **Save password** checked (the default), a password or passphrase goes to the system keychain after it works: the Keychain on macOS, the Secret Service through `secret-tool` on Linux, or the Credential Manager on Windows, as `Route22:user@host:port`. Unchecking it deletes the saved one. A saved password the server rejects is deleted and asked for again. Forgetting the server, deleting the session or changing its host, port or user also deletes it. Without `secret-tool` on Linux, the app asks on every connection.

## ~/.ssh/config

Route22 reads `~/.ssh/config`. For each connection, what you type wins, then the config, then OpenSSH's defaults. It understands:

- `Host` patterns with `*`, `?` and `!`, and `Include`.
- `Match` with `all`, `host`, `originalhost`, `user` and `localuser`, negated with `!`. Like OpenSSH, `Match` is checked again once `HostName` and `User` are known. A `Match` with a criterion Route22 cannot check, such as `exec`, never applies.
- `HostName`, `User`, `Port`, `IdentityFile`, `CertificateFile`.
- `ProxyJump`: each jump host is checked like any server and signs in with the agent or its keys.
- `ProxyCommand`: run with `/bin/sh -c`, or `cmd.exe` on Windows, connecting through its input and output.
- `ForwardAgent`, `ServerAliveInterval`, `ServerAliveCountMax`.
- `LocalForward`, `RemoteForward`, `DynamicForward`, opened with every connection.
- `SetEnv`, and `SendEnv` for local variables.
- The `%h`, `%p`, `%r`, `%u` and `%d` tokens, and `~`.

## Server keys and known_hosts

Server keys are checked against `~/.ssh/known_hosts` and the system's (`/etc/ssh/ssh_known_hosts`, or `%ProgramData%\ssh\ssh_known_hosts` on Windows). Like OpenSSH, a server on a port other than 22 is also checked against its host's entry without a port.

- **A new server** shows its key fingerprint and asks whether to trust it. Compare it through a channel you trust, such as the provider's console, before choosing **Yes**, which saves it the way OpenSSH does.
- **A changed key** is refused, and a dialog shows the saved and the new key, with **No** selected. This happens when a server is reinstalled, but also when someone intercepts the connection: check the new key first. **Yes** replaces it in `~/.ssh/known_hosts`, where other servers on the same line keep their key; the system's file is never changed.
- **A revoked key** is always refused.

`K` lists the saved keys, searchable by host or fingerprint. `Delete` forgets one, keeping the other lines and comments, and the next connection asks again.

## Staying connected

Connections send a keepalive every 15 seconds and close after three go unanswered, so a connection lost behind a NAT or firewall shows up within a minute. `ServerAliveInterval` and `ServerAliveCountMax` change both, and `ServerAliveInterval 0` turns them off; the preferences can override them.

When a connection drops by itself, Route22 reconnects after 2, 5, 10 and 30 seconds, then gives up. It reopens the tunnels and as many terminals as were open; they start new shells, so what ran in them is lost. It stops when it needs a password that is not saved or when the server's key is unknown or changed, and `x` or **Stop reconnecting** ends the wait. Automatic reconnection can be turned off in the preferences.

## Terminals

`s` opens a terminal, or resumes the open ones. A session can open up to 9 terminals over the same connection, without signing in again; tabs at the top show them by number, and `•` marks one that printed output in the background. Click a tab to show it, `+` to open another, `×` to close one.

Inside a terminal, every key goes to the remote program except `Ctrl+]`, which starts a command:

| Keys | Action |
| --- | --- |
| `Ctrl+]` `c` | Open another terminal |
| `Ctrl+]` `n` / `p` (or `→` / `←`) | Next / previous terminal |
| `Ctrl+]` `1`…`9` | Go to a terminal by number |
| `Ctrl+]` `x` | Close the terminal, after confirming |
| `Ctrl+]` `[` | Scroll back with `↑ ↓ PgUp PgDn Home`; `End` or `Esc` returns |
| `Ctrl+]` `/` | Search the history; `n` / `N` go to older / newer matches |
| `Ctrl+]` `s` | Snippets: `Enter` runs one, `Tab` types it, `Ctrl+N` new, `Ctrl+E` edit, `Delete` |
| `Ctrl+]` `l` | Start or stop logging to a file |
| `Ctrl+]` `b` | Broadcast: type into every open terminal of every session |
| `Ctrl+]` `\|` / `o` | Two terminals side by side / type into the other one |
| `Ctrl+]` `Ctrl+L` | Lock Route22 (with a lock password set) |
| `Ctrl+]` `Esc` | Back to the session, keeping the terminals open |
| `Ctrl+]` `Ctrl+]` | Send `Ctrl+]` itself |

**History.** Each terminal keeps 1,000 rows that scrolled off the screen (100 to 100,000 in the preferences). Scroll with the wheel or `Ctrl+]` `[`; the view stays still while output arrives, and typing returns to the live screen. Full-screen programs such as `vim` draw on the alternate screen, which keeps no history, as in any terminal.

**Copying.** Drag over the text to select it; releasing copies it, and a double click copies a word. Copying uses OSC 52, so it reaches your clipboard even through tmux or another SSH session, when your terminal allows it (tmux needs `set-clipboard on`). Remote programs can copy the same way, as vim and tmux do when they yank, with a notice that names the session, but they can never read the clipboard.

**Pasting.** When the program in the terminal does not support bracketed paste, as older shells do not, each pasted line would run at once, so Route22 shows the text and asks first.

**Mouse.** Programs that use the mouse, such as `vim`, `htop` and `mc`, get clicks, drags and the wheel; hold `Shift` to select text instead.

**Logs** go to the `logs` folder next to the settings, one file per terminal named after the session and the time, as plain text without colors: the rows that scroll off and, when logging stops, the rows still on screen. The alternate screen is not logged. The tab bar shows `● REC` while logging and `BROADCAST` while broadcasting.

**Snippets** are saved commands, shared by all sessions.

`exit` closes only that terminal. OpenSSH allows 10 sessions per connection by default (`MaxSessions`), and SFTP takes one; if the server refuses another terminal, the notice says so.

## Files (SFTP)

`f` opens the session's files: the Local pane on the left, Remote on the right. `F6` or `1` / `2` / `3` move between the sidebar and the panes, and `Esc` returns to the session.

| Keys | Action |
| --- | --- |
| `↑` `↓` / `Enter` | Select / open a folder or preview a text file (up to 64 KiB) |
| `←` / `Backspace` | Parent folder |
| `g` / `r` | Go to a folder / refresh |
| `F5`, `d` / `u` | Transfer the selection / download / upload a file or folder |
| `Space` | Mark items to download, upload or delete together |
| `m` / `F2` / `Delete` | Create a folder / rename / delete |
| `a` | Change a remote item's permissions, in octal |
| `E` | Edit a remote file in your local editor |
| `/` / `S` / `.` | Filter by name / sort by name, size or date / hide dotfiles |
| `Ctrl+X` | Cancel the transfer running |

**Transfers** copy files or whole folders. Downloads suggest the folder open in the Local pane; uploads go to the folder open in Remote. An existing file is kept unless **Replace if it exists** is checked; a folder merges into an existing one, leaving links and special files out. Files keep their modification time.

- **Progress**: a transfer that takes more than half a second shows a toast with a bar, the amount copied, the speed and the time left. Terminals with a progress bar of their own, such as Windows Terminal, Ghostty or WezTerm, show it there too.
- **Queue**: you don't have to wait; while one runs, up to five more wait in line per session. Other remote actions wait for the queue, since the SFTP channel serves one request at a time.
- **Resume**: a file transfers to a `.route22-part` file next to its destination. If the transfer fails, the part stays, and transferring the same file to the same place again resumes where it stopped, unless the source changed since. `Ctrl+X` cancels, after confirming, and removes the part.

**Editing** with `E` downloads the file to a private temporary folder and opens `$VISUAL` or `$EDITOR` (arguments such as `code -w` work), or `notepad` on Windows and `vi` elsewhere. When the editor closes, a changed file replaces the remote one; an unchanged one sends nothing. If the file changed on the server meanwhile, it is not overwritten. When that happens, or the upload or the editor fails, the notice says where your copy is.

**Deleting** always asks first. Deleting a folder counts what is inside, says so, and removes everything; links are removed, never followed.

The panes show size, date and permissions as the width allows. Dates follow `ls`: the time for the last six months, the year before that. Listings stop at 20,000 entries. If the server stops answering for 30 seconds, only the SFTP channel closes; the terminals and tunnels keep running, and `f` opens SFTP again.

## TCP tunnels

Select a session and press `l` to see its tunnels. Tunnels are written the way `ssh` takes them:

| Tunnel | Like | What it does |
| --- | --- | --- |
| `L 8080:db.internal:5432` | `ssh -L` | Port 8080 here reaches `db.internal:5432` through the server. |
| `R 9000:localhost:3000` | `ssh -R` | Port 9000 on the server reaches `localhost:3000` from here. |
| `D 1080` | `ssh -D` | Port 1080 here is a SOCKS5 proxy through the server. |

Tunnels listen on loopback only unless they name an address first, such as `L 0.0.0.0:8080:db:5432`, or `*` for every address. A remote tunnel on another address needs `GatewayPorts` on the server. A disconnected session connects first.

A session keeps several tunnels; each has its own **Close tunnel** action. They close with the connection and reopen when it reconnects. Tunnels in the session's **Tunnels** field, and the config's `LocalForward`, `RemoteForward` and `DynamicForward`, open with every connection.

The list shows the session's saved tunnels by name, then the last five opened by hand, then any other open tunnel; `⇢` marks the open ones. Typing filters it by name or tunnel.

| Key | Action |
| --- | --- |
| `Enter` | Open the tunnel, or close it if open |
| `Ctrl+N` | Save a new tunnel with a name |
| `Ctrl+E` | Edit a saved tunnel, or save a recent or open one |
| `Ctrl+O` | Open a tunnel once, without saving it |
| `Delete` | Delete a saved tunnel, or forget a recent one |
| `Esc` | Clear the search, then go back |

Each saved tunnel in a session has its own name, whatever the case. Saved and recent tunnels stay with the session between runs and are deleted with it.

## Command line

```sh
route22                         # open the app
route22 deploy@example.com      # open it and connect
route22 ssh://deploy@example.com:2222
route22 -p 2222 -l deploy -i ~/.ssh/id_deploy example.com
route22 prod                    # a saved session or server with the alias prod
route22 export > servers.json   # saved servers as JSON
route22 import servers.json     # save them on another computer (- reads stdin)
route22 --version
route22 --help
```

A destination reuses a session with the same alias, or the same host, port and user, and saves a new one otherwise. Route22 does not run remote commands.

The export holds each server's destination, alias, group, key path, tunnels, environment, startup command and agent forwarding. Passwords never leave the keychain, so it holds none. Import checks the whole file before saving anything and updates servers already saved with the same host, port and user.

## Preferences and the lock

`o` opens the preferences: terminal history, the keepalive interval (empty follows `~/.ssh/config`, `0` turns it off), automatic reconnection, the launch animation, the lock password and how long to wait before locking an idle app.

With a **Lock password**, Route22 asks for it when it opens and after `Ctrl+L` (`Ctrl+]` `Ctrl+L` in terminals, where `Ctrl+L` clears the screen), or after the minutes set in **Lock when idle**, and shows nothing else until it is typed; connections and transfers keep running behind it. Only an Argon2id hash is saved. The lock keeps someone at your keyboard out of Route22, but it encrypts nothing: saved passwords are protected by the system keychain, and anyone who can use your account can read them there.

## Themes

`t` opens the theme manager. **No theme** keeps your terminal's colors; **Ocean**, **Amber**, **Light**, **Forest**, **Ember**, **Orchid** and **Graphite** color every part of the screen, and **Contrast** uses bright, saturated colors. Every built-in color keeps a contrast of at least 3:1 on common backgrounds, and themes never change the terminal's background.

| Keys | Action |
| --- | --- |
| `↑` `↓` | Preview a theme on the whole screen |
| `Enter` / `Esc` | Use it / go back to the one in use |
| `n` | New theme, copying the selected one |
| `e` | Edit it, or a copy of a built-in one |
| `r` / `Delete` | Rename / delete one of your themes |

The editor lists every color by group, with a swatch and its value or the color it inherits from. `Enter` changes a color, with one value for dark terminals and optionally another for light ones; `Backspace` or `Delete` makes it inherit again. Colors below 3:1 against your terminal's background show a warning. Changes preview at once; `s` saves and `Esc` leaves, asking first about unsaved changes.

Your own themes are TOML files in `route22/themes/`, next to the settings, and may also be written by hand. A color left out inherits, so a theme can be as short as a name and an accent. Values are `#RRGGBB`, `#RGB`, an ANSI index from 0 to 255 (0 to 15 follow your terminal's palette) or `default`; `{ dark = "...", light = "..." }` picks one per background. Files that fail to load are listed in the manager.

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

## Where things are stored

| Where | What |
| --- | --- |
| `<config>/route22/settings.sqlite` | Sessions, saved servers, snippets and preferences. Never passwords or key contents. |
| `<config>/route22/themes/` | Your themes. |
| `<config>/route22/logs/` | Terminal logs. |
| The system keychain, service `Route22` | Saved passwords and passphrases. |
| `~/.ssh/known_hosts` | Server keys you trusted. |

`<config>` is your configuration folder: `~/.config` on Linux, `~/Library/Application Support` on macOS and `%AppData%` on Windows. Settings from versions before the rename, kept in `ssh-client/`, move there on the first start.

## All shortcuts

| Keys | Action |
| --- | --- |
| `n` / `p` | New connection / saved servers |
| `Tab` / `Shift+Tab`, `[` / `]` | Next / previous session |
| `←` / `→` / `F6` | Move between the sidebar, actions and panes |
| `Enter` | Connect, or open the terminal of a connected session |
| `s` / `c` | Open or resume the terminal / open another |
| `f` | Files (SFTP) |
| `l` | TCP tunnels |
| `e` / `x` / `Delete` | Edit / disconnect / delete the session |
| `K` | Known hosts |
| `t` / `o` | Themes / preferences |
| `Ctrl+L` | Lock (with a lock password set) |
| `?` / `q` | Help / quit, after confirming; `Ctrl+C` quits at once |

The [terminal](#terminals), [file](#files-sftp) and [theme](#themes) sections list the shortcuts inside them.
