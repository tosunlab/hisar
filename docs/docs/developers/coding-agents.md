---
title: "Coding agents"
description: "Let Claude Code, Codex, omp, Hermes and other MCP clients run commands with secrets you approve, without seeing them."
---

# Coding agents

Let a coding agent find the secrets it needs and run commands with them, after you approve, without the values landing in its context.

`hisar mcp` is an [MCP](https://modelcontextprotocol.io) server on stdio. The agent sees only the vaults you make available to agents, finds items by their metadata, and passes `hisar://` references to commands that Hisar runs with the real values. It works through the desktop app (Mac or Linux), which must be running with **Settings → Developer tools → Let the command-line tool use Hisar** on.

## Set up

1. **Choose the vaults.** In Hisar, open **Settings → Developer tools → Coding agents** and turn on **Available to agents** for the vaults an agent may use. Every vault starts off, and the setting is per device. Agents can't see the other vaults at all.
2. **Connect the agent.** In the same section, click **Connect** next to your agent. New sessions load Hisar; restart the ones already running.

| Agent | What Connect does |
|---|---|
| **Claude Code** | Runs `claude mcp add --scope user --transport stdio hisar -- <Hisar's hisar> mcp --no-reveal` |
| **Codex** | Adds a `[mcp_servers.hisar]` table to `~/.codex/config.toml`, with a tool timeout long enough for an approval |
| **omp** (also in Tern) | Links Hisar's omp plugin: the MCP server, a status line that says "Hisar locked" or "Hisar unlocked", `/hisar`, and a guard against `hisar read` in its shell |
| **Hermes** | Adds Hisar's entry to the `config.yaml` that `hermes config path` names, for [website sign-in](./agent-sign-in.md) too |

**Disconnect** removes only what Hisar added. If the agent already has a server named `hisar` that Hisar didn't add, the card says so, and Hisar never changes it.

**Any other MCP client**, such as Cursor: a stdio server with the command `hisar` and the arguments `mcp --no-reveal`. In `~/.cursor/mcp.json`:

```json
{ "mcpServers": { "hisar": { "command": "hisar", "args": ["mcp", "--no-reveal"] } } }
```

`--no-reveal` leaves out the two tools that return values (`get_secret`, `get_one_time_code`). Drop it only for an agent you let read values directly.

### Connect by hand

**Claude Code** (Hisar looks for `claude` on your `PATH`, in `~/.local/bin`, `/opt/homebrew/bin`, `/usr/local/bin` and `~/.claude/local`):

```sh
claude mcp add --scope user --transport stdio hisar -- /Applications/Hisar.app/Contents/Helpers/hisar mcp --no-reveal
```

**Codex**: add this table to `~/.codex/config.toml` (or `$CODEX_HOME/config.toml`). `codex mcp add` can't set the timeouts, and Codex's default of 60 seconds per tool call would end a `run_with_secrets` call while its approval is still open.

```toml
[mcp_servers.hisar]
command = "/Applications/Hisar.app/Contents/Helpers/hisar"
args = ["mcp", "--no-reveal"]
startup_timeout_sec = 15
tool_timeout_sec = 4200
```

**omp**: Hisar ships its omp plugin inside Hisar.app on the Mac, in `/usr/share/hisar/omp-plugin` from the Linux `.deb` or `.rpm`, and in `~/.local/share/hisar/omp-plugin` from the AppImage or Flatpak; **Connect** runs `omp plugin link` on it, and **Disconnect** runs `omp plugin uninstall @tryhisar/omp-plugin`. In omp, the status line says whether Hisar is locked and `/hisar` shows its state. The agent gets `list_vaults`, `search_items`, `run_with_secrets` and `sign_in`; omp shows nothing of a `run_with_secrets` command's output until it ends, so for a long command the agent runs `hisar run` in its shell instead.

On Linux, use the path of the `hisar` your package installed.

## The tools

| Tool | What it does | Asks you |
|---|---|---|
| `list_vaults` | The vaults available to agents | Once per agent connection |
| `search_items` | Items by title, username, URL or vault: metadata, field labels and `hisar://` references, never values or notes | Once per agent connection |
| `run_with_secrets` | Runs a command with secrets from `env` (variable → reference), `envFiles` and `stdin`; output masked, at most 64 KiB per stream, timeout up to 1 hour | Every call, showing the command, directory and secrets, unless you allowed those secrets for longer |
| `sign_in` | Signs in to a website in a browser window; the agent gets the outcome, never the password | Every call; see [Let agents sign in to websites](./agent-sign-in.md) |
| `get_one_time_code` | The current one-time code of an item | Every call, unless you allowed it for longer |
| `get_secret` | Reveals one value to the agent | Every call, unless you allowed that field for longer. `private key` is always refused |

## Approvals

Every approval needs Touch ID, your master password or your iPhone: a click alone never approves an agent, because an agent that controls the screen could click. The first dialog names the agent and the app it runs in, such as "omp in Tern wants to use 1 secret".

A dialog that names secrets has a menu for how long the agent may keep exactly what it names: **Only this time** (the default), **For 1 hour**, **For 1 day** or **Always**. For omp, Claude Code, Codex and Hermes, a longer choice covers that agent's program across sessions and Hisar restarts, when Hisar can identify the program; otherwise only the first two choices appear.

- **Settings → Developer tools → Allowed without asking** lists every grant with its expiry and **Revoke**. Signing out ends them all.
- Locking keeps grants, but Hisar must unlock before using them. **Use Always permissions while Hisar is locked** (off by default) lets Always-approved requests from the same agent continue while locked.
- Denying fails the tool with "The user denied access in Hisar.", which the agent can relay to you.
- A request uses exactly the items the dialog named. If a reference names another item by the time it runs, Hisar hands out nothing.

## In the agent's shell

Commands an agent runs in its own shell, such as `hisar run --env-file .env -- npm test`, get the coding-agent rules too: they see only the vaults available to agents; `hisar run` asks for the secrets it uses; `hisar read`, `hisar get` and `hisar inject` ask unless a grant covers them; changes to items are refused. `ssh` and `git` inside the agent get only the SSH keys in vaults available to agents.

Use the shell for a long command, one that needs input, or one that needs the shell's environment. Codex's sandbox blocks the socket `hisar` uses, so in Codex use `run_with_secrets`.

## Limits

A command run with secrets has the real values. It can write them to a file, send them elsewhere or print them encoded, which masking doesn't catch, so approve only commands you would run yourself. Allowing secrets for longer lets the agent run any command with them for that time. A value from `get_secret` is in the agent's transcript and logs.

How Hisar recognizes an agent and binds approvals to it: [Coding agents, launchers and harnesses](../security/coding-agents.md).

Next: [Let agents sign in to websites](./agent-sign-in.md).
