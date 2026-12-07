# Information Architecture: Agent Chime

Brief: `docs/plans/agent-chime-decisions-2026-12-03.md`. Visual design: `DESIGN.md`. Wireframes and the questions
that need an answer are in `docs/plans/agent-chime-plan-2026-12-03.md`.

## Site Map

One window, no URLs. Views are switched from a sidebar.

- Sounds (default view) — M1
- Sessions — M2
- Routing (view key `delivery`) — when to notify, mute rules and webhooks, in Timing, Filters and Channels tabs
- Preferences — M1 as a status panel, M3 as install and update
- About and credits — M3
- Library — M3; its place in the sidebar is decided when it ships

Sidebar order: Sounds, Sessions, Routing, Preferences, About.

While the app starts, a launch screen fills the window: the app icon, the name and a progress bar.
It is not a view and has no sidebar.

## Navigation Model

- **Primary:** left sidebar, six items at most. A view appears only once its milestone ships.
- **Secondary:** agent tabs at the top of Sounds (`All agents`, then each installed agent). Routing
  has a "Settings for" menu instead (`All agents`; Claude Code and Codex only when installed; Qoder
  and Pi only when registered) and three pill tabs, Timing, Filters and Channels; a tab the chosen
  agent has no rows on is not drawn. Mute rules (Filters) and webhooks (Channels) are on `All agents` only.
- **Utility:** footer of the sidebar: settings file path, engine status.
- **Narrow window:** sidebar collapses to icons below 720 px. No mobile layout.

## Content Hierarchy

### Sounds (80% of use)
1. Event rows: on/off, sound picker, play button. This is the job.
2. Agent tabs, with a mark on rows an agent overrides.
3. Volume and master desktop and sound switches.
4. Title editing and test notification, per row.

### Sessions
1. Live and recent sessions with their level.
2. Default level for new sessions.

### Routing
1. Timing ("How long it waits"), Filters ("What gets through") and Channels ("On this computer"): only the controls that the chosen agent obeys on this system.
2. On `All agents`: mute rules under Filters and webhooks under Channels, with a pointer row to Claude Code's extra filters.
3. "Only <agent>" and "Use default" once an agent is chosen, as on Sounds; a tab holding one of that agent's overrides carries a dot.
4. "Open settings file" for everything without a control.

### Preferences
1. Which agents are installed and whether their engine is the Agent Chime build.
2. What to do when it is not.

## User Flows

### Change a sound
1. Open the app on Sounds, `All agents`.
2. Pick a sound in a row; it plays once.
3. The change saves immediately.
   - If the file changed elsewhere: reload, say so, and do not overwrite.

### Override for one agent
1. Select the agent tab.
2. Change a row; it is marked "Only <agent>".
3. "Use default" on that row removes the override.

### Quiet a session
1. In chat: "keep quiet for this session". The agent calls the tool.
2. Or in Sessions: switch the row's level.

### First run
1. Preferences finds agents.
   - If no engine is found: show the install step.
   - If the original engine is found: sounds can be edited and played; Send test needs
     the Agent Chime build.

## Naming Conventions

| Concept | Label in UI | Notes |
| --- | --- | --- |
| status | Event | "Task complete", "Question", never the raw key |
| agent override | "Only Codex" | Removing it is "Use default" |
| quiet levels | Notify, Sound off, Quiet, Mute all | Same words in chat, app and docs |
| engine | Engine | The installed plugin that delivers notifications |
| sample send | Send test | Distinct from "Play", which only plays audio |

## Component Reuse Map

| Component | Used on | Behavior differences |
| --- | --- | --- |
| Agent tabs, Settings for menu | Sounds (tabs), Routing (menu) | Unsupported controls are not rendered |
| Event row | Sounds, Routing webhooks | Webhooks shows only the on/off switch |
| Level switch | Sessions, Preferences default | Same four values |
| Inline notice | All | Conflicts, missing engine, platform limits |

## Content Growth Plan

Sessions grows: show the newest 50, prune after 30 days. Library grows with imports: group by
pack and add a name filter once it passes about 40 files.

## URL Strategy

None. The last selected view and agent tab are remembered locally.
