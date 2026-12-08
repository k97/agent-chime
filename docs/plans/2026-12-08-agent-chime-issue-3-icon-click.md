# Issue #3: dark-mode alert icon and click-to-open: investigation and plan

Issue: k97/agent-chime#3. Branch `Karthik/fix-notification-icon-routing`, from `origin/main` at `f10b797e`.

Nothing in this plan has been reproduced on a running install. Agent Chime is not installed on this Mac at the moment. Everything below comes from reading the code, plus one scratch `actool` compile.

## What the code shows

### 1. The icon

- Every alert is posted by the helper `ClaudeNotifier.app` (`io.github.k97.agent-chime.notifier`) through `UNUserNotificationCenter`. For Claude Code and Codex, the engine launches it in `runClaudeNotifierApp` (`internal/notifier/terminal_notifier.go:114-115`); the helper side is `swift-notifier/.../Notification/UNNotificationService.swift:24,47`).
- `swift-notifier/scripts/build-app.sh:122-147` gives the helper a single `AppIcon.icns` made from `claude_icon.png`, which since `e237b506` is the Agent Chime light art. It never runs `actool`, so the helper has no `Assets.car` and no dark or tinted variant.
- `swift-notifier/Resources/Info.plist:21-24` sets `CFBundleIconName=AppIcon`, but no asset catalog exists for that name.
- `UNNotificationService.swift:34-38` sets `NSApplication.shared.applicationIconImage` to that light `.icns` before every send.
- The main app is already correct: `desktop/build/appicon.icon` has light, dark and tinted layers, the build compiles it to `Assets.car` with the name `appicon`, and the release job checks that it did (`.github/workflows/desktop-release.yml:81-104`).
- Scratch check: `xcrun actool desktop/build/appicon.icon --compile <dir> --app-icon appicon --platform macosx --minimum-deployment-target 10.15` (actool 27.2.1 on this Mac) produced an `Assets.car` whose `appicon` entries are `NSAppearanceNameAqua`, `NSAppearanceNameDarkAqua` and `ISAppearanceTintable`.

**Likely cause:** the helper ships only a light `.icns` and has no asset catalog for macOS to choose a dark variant from.

### 2. The click

- Claude Code and Codex alerts go through the command-line path. `buildTerminalNotifierArgsWithOptions` (`internal/notifier/terminal_notifier.go:235-252`) sends **either** `-execute <focus script>` **or** `-activate <bundle id>`. Whenever there is a cwd, it is `-execute` only.
- The script depends on the host (`terminal_focus_script.go`):
  - iTerm2 has its own script (:24-26).
  - Warp uses a focus URL (:28-30).
  - VS Code and Cursor use `buildElectronEditorFocusScript` (:48-50).
  - Terminal.app and other terminals use `claude-notifications focus-window <bundle> <cwd>` (:52-58).
  - kitty with remote control, and tmux, never reach this function (`kitty.go:41`, `tmux.go:115`).

  The `focus-window` script It runs as a separate background process (`OwnedCommand.swift:46,59`). When matching the window title fails, or permissions are missing, it falls back to activating by PID (`ax_focus_darwin.go:33-42,420,427`). macOS 14 and later often ignores activation requests from a background process that did not receive the click.
- The helper already supports both flags together. `-execute` plus `-activate` selects `.executeAndActivate` (`ArgumentParser.swift:142`, `ActionExecutor.swift:72-76`): it runs the script, then activates the app from the helper, which is the process the user clicked. The engine already sends both flags for kitty and tmux (`kitty.go:41-58`, `tmux.go:115`).
- `clickToFocus` defaults to on and nothing in Agent Chime turns it off (`internal/config/config_defaults.go:41`, `desktop/settings/delivery.go:69`).
- Gemini CLI, Antigravity and OpenCode use the structured `--send-json` path. On macOS its only click action is `desktop_thread_v1`, which covers Codex desktop threads. These agents have **no** click action at all (`internal/notifier/delivery.go:111-121`).
- Ghostty with Codex gets no action, because the terminal ID is captured only for Claude (`internal/hooks/hooks.go:323-345`). Ghostty with Claude goes through `exactGhosttyNotifierArgs`, which also sends `-execute` only (`terminal_notifier.go:28-34,81-83`).
- Pi has the same either/or choice in `sendNativeDesktopContext` (`send_context_darwin.go:33-38`).
- `hooks.go:338` says "Codex click-to-focus is not a declared feature".
- The Claude desktop app depends on whether hooks inherit `__CFBundleIdentifier`. If they do not, the engine falls back to `com.apple.Terminal`, the wrong app (`terminal_darwin.go:36-62`).

**Likely cause (not reproduced):** for Claude Code and Codex in most hosts, nothing activates the host from the process the user clicked. The fallback in `focus-window` is the kind of activation macOS ignores.

## Plan

### Step 0: Reproduce first (owner's Mac, needs approval)

Approved by the owner on 2026-12-08: install alpha.5 on the real profile, with Claude walking through it. Record each of these:

1. **Icon control.** In dark mode, does the main Agent Chime app's icon in the Dock and Finder look dark? Record System Settings → Appearance → "Icon & widget style". If the main app also stays light, Step 1 alone cannot meet the issue, so stop and re-plan.
2. **Alert icon.** Which icon does an alert show in dark mode?
3. **Clicks.** Trigger one Claude Code alert each from Terminal.app, VS Code, and tmux in Terminal (the control: it already sends both flags), plus one Codex CLI alert from Terminal.app. Before each click, bring another app to the front. Record whether the click brings the right window forward.
4. **Engine evidence.** Record the `bundleID=` lines and the clickToFocus value from `notification-debug.log` in the plugin root (`internal/logging/logging.go:33`).

→ verify, per case:
- Terminal or VS Code fails while tmux works: this confirms cause 2 for that host.
- The click works in a case: drop that host from Step 2.
- tmux also fails: cause 2 is wrong (helper activation itself is ignored), so stop and re-plan.

### Step 1: The helper gets the app's dark-mode icon (`swift-notifier/`)

1. In `build-app.sh`, after the `.icns` block, compile `$REPO_ROOT/desktop/build/appicon.icon` into `$APP_BUNDLE/Contents/Resources` with the same `actool` arguments as above. If `actool` fails, warn and continue, as the `.icns` block already does: the signing smoke test and `make` run an older Xcode.
2. In `Resources/Info.plist`, set `CFBundleIconName` to `appicon`. Keep `CFBundleIconFile=AppIcon` as the fallback for macOS 15 and older.
3. Delete the runtime icon override at `UNNotificationService.swift:34-38`. Keep the `send(…admitted:…)` signature on line 33.
4. In `desktop-release.yml`, after the helper build, check the helper's `Assets.car` the same way as the main app's (lines 97-104), so a skipped compile fails the release instead of shipping silently.

→ verify:
- `bash swift-notifier/scripts/build-app.sh --no-register`, then `xcrun assetutil --info …/ClaudeNotifier.app/Contents/Resources/Assets.car` lists `appicon` for Aqua and DarkAqua.
- `plutil -extract CFBundleIconName raw` prints `appicon`.
- `swift test` in `swift-notifier/` passes.
- Release-guard check: the same `assetutil --info … | grep` lines as `desktop-release.yml:97-104`, pointed at the locally built helper, pass.
- Owner check: in dark mode, after re-registering the helper or restarting Notification Centre (icons are cached per bundle ID), an alert shows the dark icon.

Signing and fingerprints are unaffected:
- `Assets.car` is added before signing.
- `managed-runtime.json` hashes the executable after signing.
- The bundle fingerprint is computed fresh each time.
- The bundle ID is unchanged.

### Step 2: The click activates the host app (`internal/notifier/`)

1. In `buildTerminalNotifierArgsWithOptions`, when a focus script exists, send `-activate bundleID` together with `-execute script`, instead of `-execute` alone. Hosts that already worked in Step 0 are left alone.

   Behaviour change, to name in the commit: the helper activates after the script exits (`ActionExecutor.swift:73-76`), and with `-activate`, clicking an alert for an app that has quit now launches that app (`ActionExecutor.swift:94-113`).
2. Update the tests that assume one flag or the other (`notifier_test.go`, `notifier_action_policy_test.go`, `kitty_test.go`, `warp_focus_test.go`), and add one case: with a cwd, the arguments contain both flags.

→ verify:
- `source /Users/karthik/Work/Labs/agent-notifications/.superpowers/sdd/agent-chime-plan-2026-12-03/isolated.sh; isolated go test ./internal/notifier/...`. Never run `go test ./...` at the repo root.
- Owner check: in Terminal.app and in VS Code, clicking an alert brings that window to the front.

### Out of scope: proposed as a new issue

- Click actions for Gemini CLI, Antigravity and OpenCode on macOS (the structured path).
- Ghostty with Codex.
- Ghostty with Claude, and Pi, unless the owner pulls them into Step 2 after Step 0. Each is a one-line change of the same kind.
- Detecting the Claude desktop app.

Each is new behaviour in the original engine, not a one-flag fix.

## Step 0 results (2026-12-08, alpha.5 on the owner's Mac, dark mode)

Setup before the tests:
- Removed 11 stale registrations of the helper's bundle ID (old dry-run copies and mounted disk images), with the owner's approval. Only the `/Applications` copy and the engine's `generation-…151148438.app` remain registered.
- `clickToFocus` is on, and no terminal is forced in settings.

Method: Claude Code ran with `claude -p` in the given folder, then Finder was brought to the front. Claude pressed the banner's **Open** action through Orca's accessibility control. A physical mouse click was not tested yet.

| Case | Host the engine detected | After **Open** |
|---|---|---|
| A. Terminal.app | `com.apple.Terminal` | Terminal came to the front, on the right window |
| B. VS Code (simulated by setting VS Code's env vars) | `com.microsoft.VSCode` | VS Code came to the front, on the `chime-test-b` window |
| C. tmux in Terminal.app | `com.apple.Terminal` (tmux path) | Terminal came to the front, on the right window |
| E. Orca (the owner's usual host) | `com.stablyai.orca` | Orca came to the front as an app. There is no proof it selected the right session. |
| F. Claude desktop app (simulated by setting its env vars) | `com.anthropic.claudefordesktop` | Claude came to the front |
| D. Codex CLI | not run | Agent Chime's Codex hooks are not trusted in Codex `/hooks` yet, so no alert fires |

- **Icon:** confirmed light. The banner shows a white tile with a bell on a dark background.
- **Main app icon:** dark in the Dock and Finder (owner's screenshots), so the Mac does draw dark icons and Step 1 can meet the issue.

![alpha.5 banner in dark mode](/private/tmp/claude-501/-Users-karthik-orca-workspaces-agent-notify-interface-fix-notification-icon-routing/69e85bdf-4a06-4253-a1ab-f8d9761df58c/scratchpad/alpha5-banner-crop.png)

Physical click (owner, 17:34): a Claude Code alert from Terminal.app, clicked with the mouse while another app was in front. Terminal came to the front 3 s after the alert.

**Verdict, per this plan's Step 0 rules:** the click bug did not reproduce for Terminal, VS Code, tmux, Orca or Claude desktop. Step 2's code change is not justified by this evidence, so it is on hold. Step 1 (the icon) stands.

## Questions for the owner

:::question
Can I run Step 0, a real install and click test, on your Mac?

The code points to the cause, but nothing has been reproduced. A test needs Agent Chime installed on your real profile, with LaunchServices registration and notification permission, and you to click the alerts in dark mode.

- [x] Yes: install alpha.5 and I'll walk you through it
- [ ] Yes, but with a local dev build of this branch instead
- [ ] No: build the fix and test it once afterwards

Recommended: Yes: install alpha.5 and I'll walk you through it
:::

:::question
Which hosts must open on click in this fix?

The one-flag change covers Claude Code and Codex in Terminal, iTerm2, Warp, kitty and VS Code. Gemini CLI, Antigravity, OpenCode, Ghostty with Codex, and the Claude desktop app each need new engine work.

- [x] Claude Code and Codex in terminals and VS Code now; the rest as a new issue
- [ ] All agents and hosts in this branch

Recommended: Claude Code and Codex in terminals and VS Code now; the rest as a new issue
:::

:::question
Both fixes change the original engine's files (`swift-notifier/`, `internal/notifier/`), which can conflict when upstream is merged later. Is that acceptable?

The icon fix could live only in Agent Chime's packaging step instead, by recompiling the helper's icon after it is built. That is more code, but it leaves the original's files alone.

- [x] Change the original's files: smallest diff
- [ ] Keep the icon fix in Agent Chime's packaging; change only the click line in the original

Recommended: Change the original's files: smallest diff
:::

## Questions after Step 0

:::question
When you saw a click fail, where was the agent running?

Every host tested above came to the front when the alert was opened. Your report must have come from a case not covered. Orca is where your sessions run, and it only came forward as an app, possibly on a different session.

- [ ] Orca: the app came up, but not the session or worktree the alert was about
- [ ] Orca: nothing came up at all
- [ ] An alert from Gemini CLI, Antigravity or OpenCode
- [ ] Codex (the CLI or the desktop app)
- [x] Not sure

Recommended: Not sure
:::

:::question
Can you do one physical click test?

The tests above pressed the alert's Open action through accessibility, not with the mouse. I trigger one alert from Terminal with Finder in front, and you click the banner with the mouse.

- [x] Yes, now
- [ ] Skip: Open is close enough

Recommended: Yes, now
:::

:::question
What should this branch fix?

The icon bug is confirmed and its fix is small (Step 1). The click problem did not show up in any tested host, so changing click code now would be a guess.

- [x] Icon only now; the click problem waits for your answer above, and the agents with no click action at all go to a new issue
- [ ] Icon now, plus Step 2 anyway

Recommended: Icon only now; the click problem waits for your answer above, and the agents with no click action at all go to a new issue
:::
