# Security policy

Route22 handles SSH credentials and decides which servers to trust, so a
security flaw can expose passwords or connect you to the wrong machine. Please
report one privately rather than in a public issue.

## Reporting a vulnerability

Use GitHub's private vulnerability reporting: open the repository's
**Security** tab and choose **Report a vulnerability**. Only the maintainers
can read the report.

Include what you can of:

- the Route22 version (`route22 --version`) and your operating system;
- the steps that show the problem, and what an attacker gains from it;
- whether the server, the network or the local machine must be controlled by
  the attacker.

You will get a reply once the report has been read. A fix is released as a new
version, and the advisory credits you unless you prefer otherwise.

## Supported versions

Until 1.0, only the latest release receives fixes. Update before reporting, in
case the problem is already fixed.

## Scope

Reports are especially welcome about:

- **Host keys:** connecting to a server whose key is unknown, changed or
  revoked without the user's confirmation, or saving a key the user did not
  accept.
- **Credentials:** passwords, passphrases or one-time codes reaching the
  settings database, logs, the screen or another server, or saved passwords
  readable by other users of the machine.
- **The terminal:** output from a server or a file name that escapes its pane,
  moves the cursor outside it, writes to the clipboard or runs commands on the
  local machine.
- **Files:** a download or upload that writes outside the chosen path or
  replaces an existing file.
- **Release archives:** binaries or checksums that do not match the source.

Out of scope: flaws in SSH servers themselves, attacks that need control of
the local user account, and the missing code signatures on the binaries,
which are a known limitation.
