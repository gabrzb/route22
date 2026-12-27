# Changelog

Notable changes to Route22. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/). Each release publishes its section
of this file as the GitHub release notes.

## [Unreleased]

## [0.5.0] - 2026-12-27

### Changed

- A line of `known_hosts` that cannot be read is skipped, as OpenSSH does,
  instead of blocking every connection.
- A new lock password is hashed with three Argon2id passes instead of one. A
  password already set keeps working; set it again to use the stronger hash.

### Fixed

- A terminal or SFTP channel the server does not answer times out alone, without
  closing the other terminals, tunnels and transfers of the connection.
- Replacing a server's changed key keeps the key of the other servers on the same
  line of `known_hosts`, and a failed write no longer loses the old key.

### Removed

- DSA (`ssh-dss`) keys no longer work for signing in. OpenSSH dropped them too.

## [0.4.0] - 2026-12-23

### Added

- `x` and **Stop reconnecting** end the wait for an automatic reconnection.
- Pasting text with line breaks into a program that would run each line at once
  shows the text and asks first.
- **Lock when idle** in the preferences locks the app after some minutes without
  a key or the mouse.
- `Ctrl+]` `Ctrl+L` locks the app from a terminal.
- When a `ProxyCommand` fails, the notice shows the last thing it said instead of
  only `EOF`.

### Changed

- Terminals open as `xterm-256color`, so programs use 256 colors and shells such
  as Ubuntu's turn on their color prompt.
- Terminal history takes less memory: rows drop their trailing blanks, and a
  full history no longer slows down heavy output.
- Error notices stay for eight seconds instead of three, so there is time to
  read them.

### Fixed

- Replacing a file on a server without `posix-rename` moves the old one aside
  and back if the upload cannot finish, instead of deleting it first.
- Replacing or editing a file keeps its permissions; it became readable only
  by its owner, which broke scripts and files that services read.
- A transfer starts over when its source changed after the attempt that left a
  part, instead of joining two versions of the file.
- An edit is kept on this computer when the editor exits with an error after
  saving, instead of being deleted.
- Saving a remote file that someone else changed while it was being edited no
  longer overwrites their version; the edit is kept on this computer.
- When an edited file cannot be uploaded for lack of permission, the notice says
  where the edit is kept.
- Pasting sends line breaks as Enter, as terminals do, and while broadcasting
  each terminal gets the paste the way its own program asked for.
- Deleting marked folders works while a filter hides them from the listing.
- The confirmation to delete a folder counts the links in it; a folder with
  only links was called empty.
- Forgetting two keys in a row from a filtered list of known hosts no longer
  crashes Route22.
- The search fields of snippets, tunnels and known hosts follow the window's
  size, as the one of saved servers does.
- Forgetting or replacing a server key keeps a `known_hosts` that is a symbolic
  link, and changes the file it points to.
- Leaving a shell whose last command failed no longer shows an error notice.
- Boxes of programs such as `dialog` and `mc` draw as lines instead of letters
  such as `lqqk`, and runs of a repeated character no longer lose most of it.
- `clear` erases the terminal's history too, as in other terminals.
- Programs that turn off line wrapping, save the cursor with its colors or ask
  whether the terminal is alive get what they expect.

### Security

- Releases are built with an up-to-date Go, whose `net` and `encoding/asn1` fix
  the vulnerabilities GO-2026-4971 and GO-2026-5972.
- On Windows, a server can no longer place downloaded files outside the chosen
  folder with names that hold a backslash or a drive letter.
- Automatic reconnection stops when the server's key changed, instead of trying
  the same server again.
- Pasted text can no longer end the terminal's bracketed paste early and run
  commands, as escape characters are left out.
- A notice says when a remote program changes your clipboard, and from which
  session, so a server cannot swap what you are about to paste unseen.

## [0.3.1] - 2026-12-11

### Added

- The terminal's title names the current session, and only Route22 while the
  app is locked.
- Transfers show in the terminal's own progress bar, in its tab or taskbar,
  where the terminal has one.
- The notice of a dropped connection counts down to the next attempt.
- The session panel says how long the connection has been up.
- Saved tunnels: `l` opens a list of the session's tunnels, where they are
  saved by name, edited, deleted, opened and closed.

### Changed

- Recent tunnels show in the tunnel list instead of as **Reopen tunnel**
  actions in the session panel.
- Dialogs are up to 80 columns wide, so longer tunnels fit.
- The rule under the header fades from the logo's color to the muted one.
- The transfer bar fills from the muted color to the accent at its edge.
- **Delete session** sits apart from the other actions, in the danger color.
- The sidebar and the session panel both speak of sessions, where one said
  Connections and the other SSH sessions.

## [0.3.0] - 2026-12-09

### Added

- **Show the launch animation** in the preferences turns the animation off.

### Changed

- Notices stack in the bottom-right corner, the newest at the bottom, instead
  of hiding one another; the transfer progress stacks with them.
- The help lists the shortcuts it was missing: `Ctrl+C`, `PgUp` `PgDn` `Home`
  `End`, `j` `k`, `Backspace` for the parent folder, `Tab` in snippets and more.
  The Local pane's footer shows `Space` to mark.
- The launch animation drives down a desert road at dusk instead of a city:
  a neon grid, mesas and a striped setting sun, in synthwave colors on dark
  terminals and the theme's on light ones. On dark terminals the road is
  painted in full-color pixels, two to a cell, and the logo takes the
  sunset's colors too. The car is a race car, with a rear wing and fat tires.
- The launch scene opens out of the horizon as the sun rises, and the car
  overtakes the camera, holds in the middle of the road and speeds off until it
  vanishes on the horizon before the scene fades. The animation lasts about
  5.6 seconds.

## [0.2.1] - 2026-12-08

### Changed

- The launch animation follows a car down the avenue of a wireframe city, in
  the theme's colors, before fading into the logo.

### Fixed

- Scrolling the terminal while dragging a selection no longer crashes Route22;
  the scroll ends the selection.

## [0.2.0] - 2026-12-06

### Added

- Releases sign `checksums.txt` with cosign (keyless, through Sigstore); the
  README shows how to verify it.

## [0.1.1] - 2026-12-03

### Added

- Each session remembers the last five tunnels opened with `l` and offers the
  ones not open as **Reopen tunnel** actions.

### Changed

- Route22 is now licensed under the Apache License 2.0 instead of MIT.
- The top bar shows only the app name, without the open session.
- Common errors read in a few words, such as "the server refused the
  connection; check the host and port", keeping what failed in front.
- Long errors wrap inside their toast or dialog, up to three lines in a toast
  and two in a form, ending with … when they go on.

## [0.1.0] - 2026-11-29

The first release.

### Sessions

- Servers stay in a sidebar between runs, with optional aliases, groups and a
  search that ignores case and accents.
- Connections send keepalives and reconnect on their own when they drop,
  reopening the terminals and tunnels they had.
- `route22 user@host`, `route22 <alias>` and the usual `-p`, `-l` and `-i`
  flags connect from the command line. `route22 export` and `route22 import`
  move saved servers as JSON, without their passwords.
- An optional lock password (Argon2id) hides the app with `Ctrl+L`.

### Terminals

- Up to nine terminals per connection, in tabs or two side by side, named
  after the title the shell sets and marked when output arrives in the
  background.
- Scrollback of each terminal's history, with search, text selection and
  copy to the clipboard, through tmux as well.
- Mouse support for remote programs, terminal logs, broadcast to every
  terminal, saved snippets, environment variables and a startup command.

### Files

- Local and remote folders side by side, with sizes, dates, permissions,
  filters, sorting and a preview of text files up to 64 KiB.
- Downloads and uploads of files and whole folders, with progress, a queue of
  up to five, cancelling with `Ctrl+X`, resuming and replacing on request.
- Editing a remote file in `$VISUAL` or `$EDITOR`, uploading it back when it
  changed.

### SSH

- Sign-in with keys, the ssh-agent, passwords, passphrases and
  keyboard-interactive prompts such as one-time codes. Passwords and
  passphrases can be saved in the system keychain: Keychain on macOS,
  `secret-tool` on Linux and Credential Manager on Windows.
- `~/.ssh/config` support for `Host`, `Match`, `Include`, `HostName`, `User`,
  `Port`, `IdentityFile`, certificates, `ProxyJump`, `ProxyCommand`,
  `ForwardAgent`, keepalives and forwards, and importing its hosts.
- New server keys are shown before they are trusted and changed keys are
  refused. A manager lists, searches and removes `known_hosts` entries, and
  can replace a changed key after confirmation.
- Agent forwarding, and local, remote and SOCKS tunnels in `ssh` syntax,
  several per session.

### Appearance

- Nine built-in themes, themes of your own in TOML files, a theme manager and
  a color editor that warns about low contrast.

### Platforms

- Static binaries for Linux, macOS and Windows on amd64 and arm64, with
  `checksums.txt` and the licenses of the bundled libraries.

[Unreleased]: https://github.com/gabrzb/route22/compare/v0.5.0...HEAD
[0.5.0]: https://github.com/gabrzb/route22/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/gabrzb/route22/compare/v0.3.1...v0.4.0
[0.3.1]: https://github.com/gabrzb/route22/compare/v0.3.0...v0.3.1
[0.3.0]: https://github.com/gabrzb/route22/compare/v0.2.1...v0.3.0
[0.2.1]: https://github.com/gabrzb/route22/compare/v0.2.0...v0.2.1
[0.2.0]: https://github.com/gabrzb/route22/compare/v0.1.1...v0.2.0
[0.1.1]: https://github.com/gabrzb/route22/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/gabrzb/route22/releases/tag/v0.1.0
