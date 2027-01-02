---
title: "The hisar CLI in five minutes"
description: "Install hisar, see how it works with and without the desktop app, and the commands you use most."
---

# The hisar CLI in five minutes

Get from zero to reading secrets from a terminal: install `hisar`, approve it once, and use the handful of commands that cover daily work.

## Install

- **Mac or Linux with the Hisar app:** **Settings → Developer tools → Install command-line tool** links the app's `hisar` onto your `PATH`, and it updates with the app.
- **Anywhere else** (Windows, servers, CI): `brew install tosunlab/tap/hisar` on macOS and Linux, or download the standalone `hisar` from a `cli-<version>` release: see [Install the apps](/get-started/install/?platform=cli).

## Two ways hisar works

| | Through the app | Standalone |
|---|---|---|
| When | The Hisar app is installed, with **Settings → Developer tools → Let the command-line tool use Hisar** on (the default) | No app, the switch off, or `hisar --standalone` (`HISAR_STANDALONE=1`) |
| Sign-in | The app's account | `hisar login`: server, email, Secret Key, master password |
| Approval | The first command in a terminal opens the app's approval window, with Touch ID, your master password or your iPhone. It lasts until 10 minutes after that terminal's last command, or until Hisar locks | The master password for each command |

`hisar status` says which one it uses. When the app is installed but not running, `hisar` starts it in the background and waits up to 10 seconds; `HISAR_NO_LAUNCH=1` turns that off for scripts.

## The commands you use most

```sh
hisar status                                   # through the app, or standalone? which account?
hisar vaults                                   # your vaults, with IDs and your role
hisar ls -v Work                               # items in a vault (metadata only)
hisar get GitHub                               # an item; secrets stay hidden
hisar get GitHub -f password                   # one field
hisar read hisar://Personal/GitHub/otp         # one value on stdout, for scripts
hisar run --env-file .env -- npm test          # a command with the secrets its .env references
hisar generate --words 5                       # a passphrase; -n 32 for a password
hisar add -v Personal --type api-credential    # add an item
```

Names are matched without regard to case. When two vaults or items share a name, `hisar` refuses and lists their IDs; an ID always selects its own vault or item, so scripts should use IDs.

## Secret references

A secret reference names one field: `hisar://<vault>/<item>/<field>`. The field is `password`, `username`, `notes`, `url`, `otp` (the current one-time code), `public key`, `fingerprint` or the label of one of your fields. Percent-encode `/`, `%` and spaces: `hisar://Work/AWS%20prod/secret%20access%20key`. In the app, the terminal button next to a field copies its reference.

SSH private keys never leave Hisar: `private key` references are refused. Use the [SSH agent](../ssh-and-git/ssh-agent.mdx).

## Everything else

- [Secrets in commands](./secrets-in-commands.md): `hisar run`, `.env` files, `hisar inject`.
- [CI and service accounts](./ci-and-service-accounts.md): secrets in pipelines without a person signing in.
- [Coding agents](./coding-agents.md): `hisar mcp` for Claude Code, Codex, omp and others.
- [CLI reference](./cli-reference.md): every command and flag.

Next: [Secrets in commands](./secrets-in-commands.md).
