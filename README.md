<h1 align="center">Route22</h1>

<p align="center">
  <img src="docs/media/intro.gif" alt="Route22's launch animation: a desert road at dusk that ends in the Route22 logo" width="800">
</p>

<p align="center"><strong>SSH, SFTP and tunnels in one terminal app.</strong></p>

<p align="center">
  <a href="https://github.com/gabrzb/route22/actions/workflows/ci.yml"><img src="https://github.com/gabrzb/route22/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/gabrzb/route22/releases/latest"><img src="https://img.shields.io/github/v/release/gabrzb/route22" alt="Latest release"></a>
  <a href="go.mod"><img src="https://img.shields.io/github/go-mod/go-version/gabrzb/route22" alt="Go version"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/gabrzb/route22" alt="License"></a>
</p>

Route22 keeps your servers in a sidebar and gives each one a full workspace: tabbed terminals, a two-pane file browser and port forwarding, all over a single connection. It reads your `~/.ssh/config`, keeps passwords in the system keychain, and runs as one static binary on Linux, macOS and Windows.

## A quick tour

![Connecting to a server, opening two terminals, downloading a file over SFTP, previewing a README, browsing themes and the shortcut list](docs/media/tour.gif)

In under a minute: add a server with `n`, open terminals with `s` and switch between them, browse both machines with `f` and download a 120 MiB file with a live progress bar, preview a text file, try themes with `t`, and see every shortcut with `?`.

## Highlights

- **Sessions that remember.** Your servers stay in the sidebar between runs, searchable and grouped. Connections survive flaky networks with keepalives and automatic reconnection.
- **Real terminals.** Up to nine terminals per server, in tabs or side by side, with scrollback search, mouse support and copy that reaches your clipboard even through tmux.
- **Files without leaving the terminal.** Browse local and remote folders side by side. Transfer whole folders, resume interrupted transfers, and edit a remote file in your own editor.
- **Tunnels in `ssh` syntax.** Local, remote and SOCKS forwards, as many as you need, opened by hand or with every connection.
- **Works with what you have.** Your `~/.ssh/config` (`Match`, `ProxyJump`, `ProxyCommand`, certificates…), your keys and agent, and your `known_hosts`.
- **Careful with secrets.** Passwords go to the system keychain, never to disk. New server keys are shown before they are trusted, and changed ones are refused.
- **Yours to style.** Nine built-in themes and an editor for your own.

## Install

Download the archive for your system from the [Releases](../../releases) page, check it against `checksums.txt`, and put `route22` (or `route22.exe`) somewhere on your `PATH`. It needs nothing else installed.

`checksums.txt` is signed with [cosign](https://docs.sigstore.dev/cosign/) by the release workflow. To verify it:

```sh
cosign verify-blob checksums.txt   --bundle checksums.txt.sigstore.json   --certificate-identity-regexp '^https://github.com/gabrzb/route22/.github/workflows/release.yml@refs/tags/v'   --certificate-oidc-issuer https://token.actions.githubusercontent.com
sha256sum --ignore-missing -c checksums.txt
```

The binaries are not signed yet. On macOS, run `xattr -d com.apple.quarantine route22` once. On Windows, if SmartScreen warns you, choose **More info**, then **Run anyway**.

With Go 1.26 or later, you can also install from source:

```sh
go install github.com/gabrzb/route22/cmd/route22@latest
```

Route22 runs in any interactive terminal. On Windows, use Windows Terminal or another terminal that supports VT sequences.

## Getting started

```sh
route22                       # open the app
route22 deploy@example.com    # open it and connect, as with ssh
route22 prod                  # connect to a saved server or ~/.ssh/config alias
```

1. Press `n`, type a host (an address or a `~/.ssh/config` alias) and press `Enter`. Port and user may stay empty.
2. The first time, check the server's key fingerprint and choose **Yes** to trust it.
3. Press `s` for a terminal, `f` for files or `l` for a tunnel.

Press `?` at any time to see every shortcut. The footer always shows the ones for where you are.

## Essential shortcuts

| Keys | Action |
| --- | --- |
| `n` / `p` | New connection / saved servers |
| `Tab` / `Shift+Tab` | Next / previous session |
| `s` / `f` / `l` | Terminal / files / tunnel |
| `Ctrl+]` | Terminal commands: `c` new tab, `/` search, `\|` split, `Esc` back |
| `F5` / `Space` | Transfer the selected file / mark several |
| `e` / `x` | Edit / disconnect the session |
| `t` / `o` | Themes / preferences |
| `?` / `q` | Help / quit |

## Learn more

- **[User guide](docs/GUIDE.md)**: every feature and shortcut, sign-in options, `~/.ssh/config` support, themes and where data is stored.
- **[Architecture](ARCHITECTURE.md)**: how the code is organized, for contributors.
- **[Security](SECURITY.md)**: how to report a vulnerability privately.

## Development

```sh
go run ./cmd/route22   # run from source
go test ./...          # tests; the SFTP ones use OpenSSH's sftp-server when installed
go vet ./...
```

To contribute, fork the repository, make your change on its own branch (`feat/…`, `fix/…`, `docs/…`) and open a pull request. Before you push, make sure `gofmt -l .` prints nothing and that `go vet ./...` and `go test ./...` pass; run `go run ./tools/thirdparty` after changing dependencies. Commit subjects follow [Conventional Commits](https://www.conventionalcommits.org/), and user-visible changes get a line under **Unreleased** in [CHANGELOG.md](CHANGELOG.md). [AGENTS.md](AGENTS.md) and [ARCHITECTURE.md](ARCHITECTURE.md) explain the rules of the code.

CI runs the same checks on Linux, macOS and Windows for every pull request. Releases are published by the maintainer.

## License

[Apache License 2.0](LICENSE). The licenses of the libraries built into Route22 are in [THIRD_PARTY_LICENSES](THIRD_PARTY_LICENSES), which ships with every release.
