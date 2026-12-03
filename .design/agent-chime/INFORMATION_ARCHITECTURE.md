# Information Architecture: Agent Chime

Brief: `docs/plans/agent-chime-decisions-2026-12-03.md`. Visual design: `DESIGN.md`. Wireframes and the questions
that need an answer are in `docs/plans/agent-chime-plan-2026-12-03.md`.

## Site Map

One window, no URLs. Views are switched from a sidebar.

- Sounds (default view) — M1
- Sessions — M2
- Library — M3
- Noise — M3
- Webhooks — M3
- Setup — M1 as a status panel, M3 as install and update
- About and credits — M3

## Navigation Model

- **Primary:** left sidebar, six items at most. A view appears only once its milestone ships.
- **Secondary:** agent tabs at the top of Sounds, Noise and Webhooks (`All agents`, then each
  installed agent).
- **Utility:** footer of the sidebar: settings file path, engine status, About.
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

### Setup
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
1. Setup finds agents.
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
| Agent tabs | Sounds, Noise, Webhooks | Unsupported controls are not rendered |
| Event row | Sounds, Webhooks | Webhooks shows only the on/off switch |
| Level switch | Sessions, Setup default | Same four values |
| Inline notice | All | Conflicts, missing engine, platform limits |

## Content Growth Plan

Sessions grows: show the newest 50, prune after 30 days. Library grows with imports: group by
pack and add a name filter once it passes about 40 files.

## URL Strategy

None. The last selected view and agent tab are remembered locally.
