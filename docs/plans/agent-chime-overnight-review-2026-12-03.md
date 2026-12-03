# Overnight build: review and decisions

Answered by the owner on 2026-12-03.

Two plans are attached: [quiet a session from chat](agent-chime-m2-quiet-plan-2026-12-03.md) and [more agents](agent-chime-agents-plan-2026-12-03.md). Nothing in either has been compiled or run.

## What one night gives you

- **Quiet:** one session can be set to Notify, Sound off, Quiet or Mute all, from a new Sessions page and from chat in Claude Code and Codex. Chat control is only proven when you try it with your real installs the next day.
- **More agents:** switch screens for OpenCode (V1 and 2) and Cursor CLI. No custom sounds for these two, because their engine path plays only the system sound. Ollama gets a short note, since no hook was found. Grok and Antigravity get test kits only. No new adapter ships.

## Corrections from the cross-check

- The quiet plan ran test suites that can register test apps with macOS on this Mac. Its commands are now limited to named new tests and compile checks. The rest is proven only by GitHub CI.
- Both plans edit the same desktop screens, so they run as one build in the order below.

| Wave | Quiet plan tasks | More-agents tasks |
|---|---|---|
| A | 1 (store and rules) | 1, 5, 7, 8 |
| B | 2, 3, 4, 5 (Sessions page) | none |
| C | 6, 8 to 11 (research spikes) | 2 |
| D | 7 (Pi) | 3 |
| E | none | 4 |
| F | none | 6 (connects the new screens) |

Left for you the next day: quiet plan task 12 and more-agents tasks 9 to 11 (real installs, real agents, Windows).

## Decisions

| Question | Answer |
|---|---|
| Commit today's fixes and push the build branches to k97/agent-chime | Yes |
| What to build tonight | Both plans, in the wave order above |
| Engine tests on GitHub | Start the macOS workflow by hand |
| Default level for new sessions | A small file of its own |
| Claude's own message under Sound off | Deliver it, with sound |
| Codex chat connection | Install at test time only, with Codex still asking before it uses the tool |
| Later Grok and Antigravity support | Same way as Claude Code |
| Which Grok or Cursor product | Research it and pick what is logical and most used |
| Added scope | Nothing |
