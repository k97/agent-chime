# Agent hooks and per-agent switches

- **A hook command must print `{}` and exit 0 even when the engine binary is gone.** Wrap it as Gemini's observer hooks are: `{ (exec -- '<bin>' …) || :; } >/dev/null 2>&1; printf '{}\n'; exit 0`, with each argument quoted (the control root has a space). A failed Remove or an Uninstall leaves the hook behind while the binary goes to the Trash.
- **Hooks inherit the parent's environment, including `CLAUDE_*`.** Never choose the agent, root or binding from an environment variable the agent passes on.
- **Per-agent switches in `desktop/` fall through silently.** `engineSetup` and `LoadCues`/`SaveCues` default to OpenCode, `engine.AgentDir` to `~/.<agent>`, and fixed lists such as `uninstallRemoveOrder` skip an agent that is not in them. Adding an agent: follow the `adding-an-agent-to-agent-chime` skill.
