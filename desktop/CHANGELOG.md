# Agent Chime changelog

All notable changes to the Agent Chime desktop app are documented in this file.
The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and the app follows [Semantic Versioning](https://semver.org/spec/v2.0.0.html).
Changes to the notification engine are in the root [`CHANGELOG.md`](../CHANGELOG.md).

## [Unreleased]

## [0.1.0-alpha.12] - 2026-12-13

### Changed

- **Sounds:** Sound and volume are one control. The speaker turns sound off and on, and the slider sets the level. At 0% sound is off.
- **Sounds:** Click the bell to turn notifications off or on. Hover over it to see what each one turns off.
- **Sounds:** Notifications and Sound sit side by side.
- **About:** The credits fit in one short list.
- **MCP server:** The page is shorter and easier to read.
- Shorter, clearer text on the Sessions, Sounds, Routing and Preferences pages.

### Fixed

- Icon buttons are centred.

## [0.1.0-alpha.11] - 2026-12-10

### Added

- **Check for Updates…** in the Agent Chime menu, below About Agent Chime. It does the same as the button on the About page.

### Fixed

- The update window shows what changed in the new version. It used to say "No release notes provided."

## [0.1.0-alpha.10] - 2026-12-10

### Changed

- The usage-counts line in Preferences is shorter.
- Agent Chime returns unused memory to macOS when its window loses focus.

### Fixed

- In Preferences, after **Apply**, the other agents' boxes can be ticked
  again; a tick closes the results, as **Done** does.
- Dragging the volume slider is no longer interrupted when a save lands
  mid-drag.
- Notification sounds prepared at a volume and not used for 7 days are now
  removed from `~/Library/Sounds`, so the cache no longer grows without limit.
  Only Agent Chime's own `agent-chime-*.caf` files are removed.
- Uninstall also moves to the Trash the temporary files the sound helper can
  leave in `~/Library/Sounds` if it quits while preparing a sound. They are now
  named `.agent-chime-*`, so other apps' files are never touched.

## [0.1.0-alpha.9] - 2026-12-09

### Added

- On a Mac whose alert volume is 0, Sounds and the result of **Send test
  notification** say that notification sounds are silent, with an **Open Sound
  Settings** button. Agent Chime only reads the alert volume; it never changes
  it. The warning updates when you come back to the app, and you can close it;
  it stays closed until the next update.

### Changed

- The setup ticks are green again. Dark mode uses a softer green than before
  the orange.
- On Sounds, the volume slider keeps one width on every tab instead of
  stretching across the window.
- Every banner and note can be closed, and stays closed until the next update,
  even if what it says stops being true and comes back. Errors, such as a save
  or a scan of the agents that failed, can't be closed.
- On Routing, the note that Gemini CLI, Antigravity, Cursor CLI and OpenCode
  ignore these settings shows on every tab and section, and now also says that
  an older engine may ignore some of them.
- In Preferences, **Check again** is now **Scan agents**.
- Screen titles stay at the top as you scroll, and shrink to a smaller title.
- On the OpenCode, Cursor CLI, Gemini CLI and Antigravity tabs, the note on why
  a tab has no settings is a grey info note, as on the other tabs.

### Fixed

- A note that wraps onto two lines centres its icon and close button, as a
  one-line note does.
- Uninstall from the app now also moves Codex's leftover plugin folder,
  `~/.codex/claude-notifications-go`, to the Trash when it holds only folders
  and an unchanged settings template. Otherwise it stays, and the uninstall log
  says so.
- In-app update no longer stops after 30 seconds on a slow connection; the
  download can take up to 10 minutes.
- Uninstall also moves Agent Chime's prepared notification sounds,
  `~/Library/Sounds/agent-chime-*.caf`, to the Trash.

## [0.1.0-alpha.8] - 2026-12-09

Test notifications and a Restart button after setup, and a steadier engine
folder for agents set up after Codex.

### Added

- After setting up agents, **Send test notification** beside Done sends one
  notification, to check that alerts reach you. An agent you haven't restarted
  yet still won't send any until you do.
- When the OpenCode desktop app is open after its setup, its row has a
  **Restart** button. Agent Chime asks first, quits OpenCode the normal way (it
  can still ask you to save), and opens it again. Agents that run in a
  terminal keep a line telling you to restart them.

### Changed

- The agent list is in alphabetical order. Claude Code is still set up last.
- Preferences shows the engine line only when the engine needs attention.
- On Routing, the note that Gemini CLI, Antigravity, Cursor CLI and OpenCode
  ignore these settings shows only on Timing and Filters, and you can close it.
- The master volume bar on Sounds and Cues sits on its own raised card, so it
  no longer looks like a selected row.
- After Codex's setup, its row asks you to trust Agent Chime's hooks when Codex
  asks, instead of sending you to `/hooks` first.

### Fixed

- Gemini CLI, Antigravity and OpenCode set up after Codex no longer run their
  engine from Codex's plugin folder, `~/.codex/claude-notifications-go`.
  Deleting or replacing that folder outside Agent Chime would silently stop
  their notifications. Agent Chime now keeps that engine in its own folder.
  This applies to new setups: if an earlier version set these agents up after
  Codex, Set up and Apply keep the old folder. To move them, Uninstall Agent
  Chime in Preferences, install this version and set the agents up again.
  Uninstall moves your notification settings to the Trash: copy
  `~/Library/Application Support/agent-notifications/config.json` first and
  put it back afterwards, or set them again. If the original
  claude-notifications is also installed, Uninstall keeps that folder and this
  does not move the engine.

## [0.1.0-alpha.7] - 2026-12-09

A glass sidebar, logos in the Service menu, and steadier setup for Codex.

### Added

- On macOS, the sidebar shows the window's system material (glass), and
  Windows 11 uses Mica. Reduce Transparency, Increase Contrast and high
  contrast give a solid sidebar; other systems keep the flat tint.
- Routing's webhook Service menu shows the Discord and Telegram logos beside
  their names. Slack, Lark and Custom keep a generic icon.

### Changed

- Routing uses the same agent tabs as Sounds, and each agent's tab shows only
  the settings that agent follows. The per-agent notes fold behind one short
  line.
- Sounds' engine and agent notes are calmer and can be closed; an info button
  by the heading brings them back.
- The Sounds controls wrap cleanly in a narrow window.
- The sidebar no longer repeats the engine status.
- The agent picker says plainly which agents Agent Chime can't set up yet, and
  its buttons sit in a footer bar.
- Preferences shows the Apply bar only while Apply has something to do.
- The new app icon now also shows on the About page, the agent picker, the
  launch screen, the Linux and helper notification icon and webhook messages.

### Fixed

- Setting up Codex no longer refuses when only an untouched copy of the
  original's settings template is left over from an earlier install, from any
  shipped version.
- Uninstall decides whether Codex's copy is Agent Chime's before Codex is
  removed, and checks again before moving it to the Trash.

## [0.1.0-alpha.6] - 2026-12-08

A new icon and a tidier Preferences page.

### Changed

- New app icon: a silver bell with an orange spark. Alerts use it too, and
  follow dark mode.
- Preferences is split into Agents, General and Help, like Routing. The engine
  status is one line, the settings file path is under General, and Uninstall
  sits in its own danger zone.
- The Sounds page's All tab shows one banner for how other agents use these
  settings, with each agent's icon, instead of one banner per agent.
- With many agents, or in a narrow window, the Sounds agent tabs show only
  their icons.
- The setup result for Codex is shorter, and a warning shows on its own line.
- A set-up agent's tick is the spark orange instead of green.

### Fixed

- Uninstall no longer stops another app that uses the `agent-chime` name, no
  longer reports an agent the installed app never set up, and moves Agent
  Chime's Codex install copy to the Trash, only when the original
  agent-notifications is not installed.
- Remove for Gemini CLI, Antigravity and OpenCode now shows when it left an
  entry you had changed.

## [0.1.0-alpha.5] - 2026-12-08

Adds Antigravity, Uninstall and the Routing page.

### Added

- **Antigravity** (`agy`) can be set up and removed under Preferences > Agents
  on macOS, and has a tab of switches. It alerts only for a finished task. Its
  hook is in `~/.gemini/config/hooks.json`.
- **Preferences > Danger > Uninstall Agent Chime…** (macOS). It removes Agent
  Chime from every agent, forgets its settings and moves the app to the Trash.
  Each release also publishes the script as `agent-chime-uninstall.sh`.
  With the original installation also present, it removes only Agent Chime's own
  pieces and lists what it left. Its log is `agent-chime-uninstall.log` in your
  user cache folder.

### Changed

- The Delivery page is now Routing: Timing, Filters and Channels tabs and a Settings for menu; nothing you saved changes.
- The app in Finder and `/Applications` is now named **Agent Chime** (was `agent-chime`).
  Copies updated in place keep the old name; the uninstaller falls back to it when
  `Agent Chime.app` is missing.
- Remove also forgets the agent's sound choices and sessions. Next to the
  original installation, Claude Code's are kept, because the two share them.

### Fixed

- The uninstaller reads the ownership record when it is indented with empty (`null`) fields.

## [0.1.0-alpha.4] - 2026-12-07

Adds usage counts.

### Added

- Usage counts: release builds send Google Analytics one event per start with the app
  version, the operating system and a random ID. On by default from the first
  start; turn it off in **Preferences > Privacy**, which also deletes the ID. See
  "Privacy" in the README.

## [0.1.0-alpha.3] - 2026-12-07

The first release that sets up notifications by itself. On macOS the app now
carries the notification engine and sets up your agents from it.

### Added

- Set up and Remove for Codex, OpenCode, Gemini CLI and Claude Code on macOS.
  Choose the agents on first launch; set them up again or remove them later
  under **Preferences > Agents**.
- Claude Code is set up through `claude plugin`, from Agent Chime's marketplace
  `agent-chime`. This needs the network and Claude Code's `claude` command. The
  plugin keeps the ID `claude-notifications-go`.
- When the original agent-notifications is installed on the Mac, the app leaves
  its setup alone and does not set up or remove any agent, except that it can
  remove its own Claude Code plugin.
- A Delivery page: when and where notifications are sent, including webhooks.
- A Gemini CLI tab of switches.
- **Open settings file** opens the settings file in a text editor.

### Changed

- Preferences no longer lists the state of each engine. The sidebar still shows
  it, and the Sounds screen says when no agent that can play sounds is set up.

### Fixed

- The app icon shows in the current macOS style again, not as an older icon
  inside a grey border.
- Without an installed engine, Sounds no longer marks every included sound as
  "File missing"; it shows the sound's name under "Needs the engine". A missing
  file of your own is still flagged.
- With only OpenCode, Cursor CLI, Pi or Qoder set up, the sidebar no longer says
  "Engine: ready"; it warns and names what is set up, such as "Engine: OpenCode only".
- Codex installed as a native Codex plugin is no longer shown as "Not installed".
  Its sounds can be edited and are listed. While the plugin is installed without
  its engine, the app says it may not notify you, and Play and Send test stay off.
- The note on the OpenCode and Cursor CLI tabs of Sounds no longer touches the
  switches below it.

## [0.1.0-alpha.2] - 2026-12-05

Second alpha. The app itself is unchanged from `0.1.0-alpha.1`; this release adds
a disk image and is the first that `0.1.0-alpha.1` can update to.

**This download is the settings app only.** It contains no notification engine and
no macOS notifier helper, so an engine must already be installed for your coding
agent. With the original project's engine you can edit Claude Code and Codex
settings and play sounds. Other features, including Send test, per-session quiet
and the newer agent screens, depend on engine changes in this repository, which
this release does not ship.

### Added

- A signed and notarized disk image: open it and drag **agent-chime** to
  Applications.

### Known limitations

- In-app updating from `0.1.0-alpha.1` has not been confirmed yet.
- macOS 12 is the declared minimum; older systems than the development Mac have
  not been tried.
- Quieting a session from chat has not been tried with real agents.
- There is no Windows or Linux download.

## [0.1.0-alpha.1] - 2026-12-05

First alpha of the desktop settings app, for macOS on Apple silicon and Intel.
The declared minimum is macOS 12; older systems than the development Mac have not
been tried. Expect rough edges.

**This download is the settings app only.** It contains no notification engine and
no macOS notifier helper, so an engine must already be installed for your coding
agent. With the original project's engine you can edit Claude Code and Codex
settings and play sounds. Other features, including Send test, per-session quiet
and the newer agent screens, depend on engine changes in this repository, which
this release does not ship.

### Added

- Settings for each notification event, with separate overrides for Claude Code
  and Codex: notifications and sounds on or off, volume and titles.
- A sound chooser with preview for each event.
- Screens for OpenCode, Cursor CLI, Pi and Qoder setups.
- Sessions page: set how loud each session is and the default level, and see the
  MCP server's connection details and tools.
- Preferences page showing the state of each engine install.
- About page with diagnostics and **Check for updates**.
- Send a test notification (needs an engine from this repository and the notifier
  helper).

### Known limitations

- In-app updating has not been tried end to end; the next alpha is its first test.
- Quieting a session from chat has not been tried with real agents.
- There is no Windows or Linux download.

To install, unzip the download and move **agent-chime** to Applications.

Agent Chime is built on
[agent-notifications](https://github.com/777genius/agent-notifications) by
777genius and is licensed under GPL-3.0-or-later. Icons: Solar by 480 Design,
CC BY 4.0.

[Unreleased]: https://github.com/k97/agent-chime/compare/chime-v0.1.0-alpha.12...HEAD
[0.1.0-alpha.12]: https://github.com/k97/agent-chime/compare/chime-v0.1.0-alpha.11...chime-v0.1.0-alpha.12
[0.1.0-alpha.11]: https://github.com/k97/agent-chime/compare/chime-v0.1.0-alpha.10...chime-v0.1.0-alpha.11
[0.1.0-alpha.10]: https://github.com/k97/agent-chime/compare/chime-v0.1.0-alpha.9...chime-v0.1.0-alpha.10
[0.1.0-alpha.9]: https://github.com/k97/agent-chime/compare/chime-v0.1.0-alpha.8...chime-v0.1.0-alpha.9
[0.1.0-alpha.8]: https://github.com/k97/agent-chime/compare/chime-v0.1.0-alpha.7...chime-v0.1.0-alpha.8
[0.1.0-alpha.7]: https://github.com/k97/agent-chime/compare/chime-v0.1.0-alpha.6...chime-v0.1.0-alpha.7
[0.1.0-alpha.6]: https://github.com/k97/agent-chime/compare/chime-v0.1.0-alpha.5...chime-v0.1.0-alpha.6
[0.1.0-alpha.5]: https://github.com/k97/agent-chime/compare/chime-v0.1.0-alpha.4...chime-v0.1.0-alpha.5
[0.1.0-alpha.4]: https://github.com/k97/agent-chime/compare/chime-v0.1.0-alpha.3...chime-v0.1.0-alpha.4
[0.1.0-alpha.3]: https://github.com/k97/agent-chime/compare/chime-v0.1.0-alpha.2...chime-v0.1.0-alpha.3
[0.1.0-alpha.2]: https://github.com/k97/agent-chime/compare/chime-v0.1.0-alpha.1...chime-v0.1.0-alpha.2
[0.1.0-alpha.1]: https://github.com/k97/agent-chime/compare/8bd295d5...chime-v0.1.0-alpha.1
