# Ollama and notifications

Ollama runs models. We found no notification hook in its
[integration docs](https://docs.ollama.com/integrations/index.md) (checked
3 December 2026), so there is nothing for Agent Chime to attach to. A plain
`ollama run` chat never notifies.

## Agents started with `ollama launch`

`ollama launch` starts other agents. The
[integration docs](https://docs.ollama.com/integrations/index.md) list Claude
Code, OpenCode and others, and the
[launch announcement](https://ollama.com/blog/launch) also names Codex.
Notifications come from that agent's own setup, so set it up with the agent's
guide:

| Agent | Command | Notification guide |
| --- | --- | --- |
| Claude Code | `ollama launch claude` | [Installation](INSTALLATION.md) |
| Codex CLI | `ollama launch codex` | [Codex](CODEX.md) |
| OpenCode | `ollama launch opencode` | [OpenCode](opencode-notifications.md) |
| Pi | `ollama launch pi` | [Pi](pi-notifications.md) |

> **Warning:** the install commands in these guides download the installer and
> engine binaries from the releases of the original upstream project,
> [777genius/agent-notifications](https://github.com/777genius/agent-notifications),
> not from this repository, which has no release yet.

## Not verified

We have not tested any agent started this way. In particular, we do not know:

- whether `ollama launch` changes an agent's config directory or profile in a
  way that bypasses installed hooks. Ollama's
  [Codex page](https://docs.ollama.com/integrations/codex.md) says
  `ollama launch codex` uses a dedicated Codex profile for that session. Its
  [OpenCode page](https://docs.ollama.com/integrations/opencode.md) says
  `ollama launch opencode` passes an inline config and your existing OpenCode
  settings still apply. We have not tested either with installed notifications.
- whether alerts fire in such a session.

## Check your setup

After you set up notifications for the agent:

1. Start the agent through `ollama launch` and finish one turn.
2. See whether the alert arrives.

If it does not arrive, do not count on alerts in sessions started with
`ollama launch`.
