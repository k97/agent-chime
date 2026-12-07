# Gemini CLI notifications

Gemini support is available on macOS amd64/arm64, Linux amd64/arm64 and Windows amd64 through the
[platform channels](PLATFORM_RELEASE_CHANNELS.md).

The integration was tested with exact **Gemini CLI 0.62.0** on macOS arm64/Intel, Linux amd64/arm64 and Windows amd64. Tests use the real CLI and its permission UI with a deterministic local
provider; they do not call the live Google model service. See qualification by OS below.

## Two fixed alerts

| Native event | Alert meaning | Fixed notification body |
| --- | --- | --- |
| `AfterAgent` | Gemini completed a turn | `Gemini CLI completed a turn` |
| `Notification` with `notification_type: ToolPermission` | Gemini requests tool permission | `Gemini CLI requested tool permission` |

`AfterAgent` does not prove task success or a final answer. Continuation can follow.
There is no promise of final-only delivery or root/nested-agent parity. Gemini
notifications do not include prompts, tool arguments, transcripts or model answers.
The integration observes these signals; it does not approve tools or change answers.

Desktop alerts are silent by default. Since **v1.50.0**, they can request the
**OS default notification cue** after explicit
`notifications.desktop.systemSound=true` consent, provided the master desktop
`sound` setting is enabled. This is not Claude/Codex custom audio, configured
volume/device playback or evidence of audible sound on every host.
Webhooks still require separate consent and configured endpoints.
**Guarded terminal-window Click-to-Focus** is an explicit opt-in for a verified **local Linux/X11** origin. The installed Gemini observer must have an active binding and a selected schema-2 `agents.gemini` profile with `clickToFocus: true` and `terminalClickConsentVersion: 1`; a global `clickToFocus: false` vetoes it. It activates only the originating terminal **window**, never an exact chat/pane. Missing permission, Wayland, remote/headless or macOS/Windows leave the alert informational. The shared strict X11 fixture and a separate [installed CLI test with a local provider](#automated-linux-desktop-e2e) cover this route; a genuine authenticated Gemini-to-click path is **not yet qualified**. [Details](CLICK_TO_FOCUS.md#guarded-local-cli-routing-qoder-gemini-cli-cursor-cli).

Questions, errors, plans, reviews, session-limit alerts, the MCP `notify` tool and the `agent-notifications` skill are not Gemini capabilities. Claude/Codex capabilities and OpenCode limits remain separate.

## Quieting a session from chat

Chat quiet is opt-in: a new install has it only if setup was run with `--chat-quiet`. The public installer does not pass `--chat-quiet`.

With chat quiet, you can ask Gemini in chat to make the current session quieter (Notify, Sound off, Quiet or Mute all). Gemini calls the `set_session_quiet` tool on the `agent-chime` MCP server. That server only answers "requested" and writes nothing. An `AfterTool` hook then reads the session ID Gemini gives hooks and stores the level, and tells Gemini whether it changed. A failed or refused call changes nothing.

With chat quiet, setup adds two things to your Gemini user `settings.json`:

- `mcpServers.agent-chime`: runs the installed Agent Notifications binary as `mcp-server --integration gemini`. It sets no `trust`, so Gemini keeps asking before each call.
- A third owned hook, `agent-notifications-gemini-session-quiet`, on `AfterTool` with matcher `^mcp_agent-chime_set_session_quiet$`.

Earlier setups named the entry `agent-notify` (matcher `^mcp_agent-notify_set_session_quiet$`). Running setup from a release after the rename moves an unchanged entry and the hook to `agent-chime`; until then chat quiet keeps working under the old name.

Setup does not change `hooksConfig`, folder trust or security settings. When setup is adding chat quiet and an `mcpServers.agent-chime` entry that Agent Chime did not write already exists, setup stops and names the file; rename or remove that entry, then run setup again. If you changed the entry Agent Chime wrote, setup also stops, with or without `--chat-quiet`; restore or remove the entry, then run setup again. Removal deletes only what the receipt records; an entry you changed is left in place and removal says so.

What running `setup-gemini update`, or `install` again, does to an existing install:

| Your install today | Without `--chat-quiet` | With `--chat-quiet` |
| --- | --- | --- |
| Has chat quiet | Keeps it. If you deleted the `agent-chime` entry, setup adds it back. An unchanged `agent-notify` entry from an earlier setup is moved to `agent-chime`. | Same |
| Has chat quiet, and you changed its `agent-chime` (or older `agent-notify`) entry | Setup stops and leaves your entry as it is. | Same |
| Has no chat quiet, including installs made before chat quiet existed | Nothing is added. | Adds the entry and the hook. |

`setup-gemini recover` does not add or remove chat quiet. To turn chat quiet off on an existing install, remove the install and set it up again without `--chat-quiet`.

Quiet, from chat and from the app's Sessions page, is supported only with the default control root. With `--control-root` set elsewhere, the level is stored where the app does not look.

This was built from Gemini CLI 0.62.0 source and docs only. Nothing has been run against a real Gemini CLI yet: the `AfterTool` input, the confirmation prompt, subagent session IDs, folder trust and other Gemini versions are unverified.

## Installation

Install Gemini CLI and make `gemini` available on `PATH`. The installer does not impose version minimums, maximums or exact-version allowlists. On macOS, Linux or Windows, use the public platform installer
shown below. Its source bundle and binaries come from the same qualified release.
The installer selects the matching native assets automatically.

### Versions and test coverage

CLI versions do not gate installation, including prereleases. An installed CLI
must still provide the hooks and settings capabilities used by the integration;
actual command or schema failures are reported at that boundary.

Native CI keeps exact 0.62.0 baseline coverage on five platforms and exact
0.65.0 coverage on Linux amd64 and macOS arm64. These pins make tests
reproducible; they do not limit the versions users may install. Each run records
the actual version, upstream source and installed package hashes. The historical
results below retain their original scope and do not qualify every CLI version.

### Platform installer selectors

On macOS, Linux or Windows, use:

```bash
(set -o pipefail; curl -fsSL https://agent-notifications.com/install.sh | bash -s -- --product gemini --desktop)
```

For webhook-only delivery, replace `--desktop` with `--webhook`; for both, specify both.
These flags choose channels explicitly; `--webhook` alone turns desktop consent off. Without channel flags, fresh public setup enables desktop only and updates preserve saved choices. Webhook URLs must be configured separately.

The combined selector is one pipeline, in canonical product order:

```bash
(set -o pipefail; curl -fsSL https://agent-notifications.com/install.sh | bash -s -- --products claude,codex,opencode,gemini --desktop --webhook)
```

Desktop/webhook choices apply to **each selected observer agent**, Gemini and
OpenCode, with consent persisted separately per agent. They do not grant or change
Claude/Codex notification channels. `--skip-agent-notify` affects only Claude/Codex
portable MCP/skill setup. Legacy `--product both` remains Claude + Codex.
The piped loader, interactive menu and all-four installation were qualified
in an isolated Linux TEST profile with real AN installers. Claude registration used
a metadata fixture. The installer evidence records qualification before publication;
current public versions are recorded in the platform channels linked above. This historical installer evidence does not qualify newer release bytes.
See [installer evidence](handoffs/gemini-installer-e2e.md).

## Settings, duplicates and lifecycle

Gemini's experimental [built-in notifications](https://geminicli.com/docs/cli/notifications/)
can duplicate desktop alerts from Agent Notifications. Choose one desktop source
manually, or use Agent Notifications for webhooks only. Setup does not switch off
Gemini's built-in notifications or modify their settings.

Use the installer's reported configuration path and Gemini guide rather
than the Claude/Codex portable MCP wizard. The `agents.gemini` profile
controls the two supported statuses and allowed delivery channels. The v1.50.0
`systemSound` option requests the OS default cue after consent; it cannot enable other event types or grant Click-to-Focus. Strict Linux/X11 window focus requires **separate per-agent terminal-click consent**. Channel consent belongs to Gemini;
OpenCode consent is separate. Webhook consent alone does not configure an endpoint.

Duplicate suppression records attempts per channel for a 60-second window, with
at most 256 hashed observation markers. It does not guarantee successful delivery
or exactly-once notification display. Missing native timestamps are scoped to one
invocation. An unsafe, unavailable or slow cache suppresses the affected attempt;
the locked cache transaction budget is 250 ms after root and private temporary-file
preflight. The caller deadline also applies to preflight, so complete claim duration
can exceed 250 ms. There is no automatic delivery retry. A crash
or cache loss can permit duplicates outside this bounded guarantee.

Restart Gemini after setup or update so its effective hooks are reloaded. Use the
installer's printed inspect, channel-change, remove and recovery commands;
installation, repeat, update, inspect and removal were exercised on all five native CI targets.
Removal revokes Gemini consent and removes only owned hooks/runtime files, preserving foreign settings and
other agents. An ownership conflict may retain disabled files for inspection rather
than overwrite another writer's edits.

## Qualification status

The native CLI and production lifecycle checks passed on all five targets for the exact v1.49.1 source in [run 38269416372](https://github.com/777genius/agent-notifications/actions/runs/38269416372). These checks use a local provider and webhooks; they do not establish desktop visibility. The desktop observations below are historical evidence from the integration qualification.

| Evidence layer | Status |
| --- | --- |
| Exact Gemini CLI 0.62.0 native hooks and permission UI | Passed on macOS arm64/Intel, Linux amd64/arm64 and Windows amd64, with a local provider fixture |
| macOS arm64 desktop and visual test | Real CLI delivered completion and tool-permission alerts through our signed helper; macOS accepted both and the owner confirmed seeing both |
| Windows amd64 native shell / notification API / visual desktop | Native CLI, production lifecycle and webhook passed; notification API and visual desktop unverified |
| Linux amd64/arm64 native shell and webhook / desktop | Native CLI and production install/update/remove/webhook passed; separate amd64 [local-provider desktop coverage](#automated-linux-desktop-e2e) below; arm64 desktop unverified |
| macOS Intel native CLI | Native CLI, production lifecycle and webhook passed; visual desktop unverified |
| Guarded Linux/X11 terminal-window focus | Shared strict daemon test plus a separate [installed Gemini CLI desktop suite](#automated-linux-desktop-e2e), both using synthetic X11 input; authenticated Gemini CLI-to-click remains unqualified |
| Public Agent Notifications availability | macOS amd64/arm64, Linux amd64/arm64 and Windows amd64; see [current platform versions](PLATFORM_RELEASE_CHANNELS.md) |

A macOS observation will not imply Windows/Linux GUI verification. Injected
contracts, actual CLI with a local provider fixture (`native_cli/provider_substitute`)
and live model-service tests are reported separately. Native tests covered equal
turns, permission approval/denial/cancellation, recovery to another turn, changed
executable updates and removal while Gemini remained running. They also verified
that a damaged receipt revokes consent, blocks new webhook delivery and preserves
foreign hooks. macOS additionally verified desktop delivery while webhooks were
disabled. Interrupted crash recovery, resume and nested sessions remain unqualified.

## Automated Linux desktop E2E

[`gemini-desktop-linux.yml`](../.github/workflows/gemini-desktop-linux.yml) builds the exact source and installs Gemini CLI **0.62.0** in a fresh TEST profile on Linux amd64. The CLI runs in a real xterm under an owned Xvfb/Openbox/dunst session and uses Gemini's supported gateway with a deterministic localhost model provider. Its native `AfterAgent` hook invokes the installed Agent Notifications executable; the test does not inject an event into the consumer or replace the notification daemon.

The suite checks the completion banner and uses `xdotool` to click it, then observes both the active window and keyboard-focus owner. Four cases cover successful focus, disabled click consent, a supported policy-disable transaction after the banner appears, and a closed originating terminal. Installation and policy enable/disable use the normal product commands with the observed generation. XRes ownership, terminal ancestry, per-agent consent and click-time revalidation remain active.

The three actionable-banner cases use the left button and require the real Dunst `ActionInvoked` signal. With click consent disabled, the banner must have no action; the test dismisses it with the middle button and requires its matching user-dismissal signal before observing focus. Negative cases check focus at repeated samples for at least 15 seconds after native click delivery, including a validated final sample; transitions between samples are not covered.

To run it on GitHub without cloud model credentials:

```bash
gh workflow run gemini-desktop-linux.yml \
  --repo 777genius/agent-notifications \
  --ref main
```

The workflow also runs automatically for relevant PRs and pushes to `main`. Its artifact records the source, CLI and product identities, bounded case results and cleanup outcome. Raw terminal output, model requests and private profiles are not uploaded. A passing result covers this local-provider completion route and automated X11 input; it does not qualify the live Google service, tool-permission clicks, sound, macOS/Windows, other terminals, panes or exact desktop chats. It also does not establish complete SDK telemetry flushing or release-wide desktop acceptance.
