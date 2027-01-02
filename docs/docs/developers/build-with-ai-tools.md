---
title: "Build with AI tools"
description: "Point AI assistants at these docs through llms.txt and the Markdown sources, and give coding agents Hisar's secrets safely."
---

# Build with AI tools

Give an AI assistant the Hisar documentation it needs, and let a coding agent use your secrets without reading them.

## Point an assistant at these docs

- **[`/llms.txt`](pathname:///llms.txt)** lists every page of this site with its one-line description, in the [llms.txt](https://llmstxt.org) format. Give an assistant `https://docs.tryhisar.com/llms.txt` and it can pick the pages it needs. The list is generated when the site is built, so it always matches the pages here.
- **The Markdown sources** are in [`docs/docs`](https://github.com/tosunlab/hisar/tree/main/docs/docs) on GitHub. Each page's **Edit this page** link opens its source.
- **The command list** is the [CLI reference](./cli-reference.md), generated from `hisar --help`.
- **The codebase map** is [CLAUDE.md](https://github.com/tosunlab/hisar/blob/main/CLAUDE.md) at the repository's root: where each package lives and where new code goes.

## Let a coding agent use your secrets

Don't paste secrets into a chat. Instead:

1. Keep `hisar://` references in your `.env` files and templates: [Secrets in commands](./secrets-in-commands.md).
2. Make only the vaults an agent needs **Available to agents**, and connect the agent: [Coding agents](./coding-agents.md).
3. The agent finds references with `search_items` and runs commands with `run_with_secrets`, or `hisar run` in its shell. You approve each use in Hisar.

For an agent that controls a browser, [Let agents sign in to websites](./agent-sign-in.md) signs it in without handing it the password.

## Build on Hisar

- **In scripts:** `hisar read` and `hisar run` are stable; `hisar status --json` reports the mode and state for tools that need to check before they run.
- **In CI:** [service accounts](./ci-and-service-accounts.md).
- **In another MCP client:** a stdio server with the command `hisar` and the arguments `mcp --no-reveal`.

Next: [Hosted or self-hosted?](../self-host/hosted-or-self-hosted.md).
