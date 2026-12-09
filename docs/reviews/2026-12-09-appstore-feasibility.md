# Can Agent Chime go on the Mac App Store?

**Verdict: not as it is, and a store edition would not do the app's core job.**
The App Store route is the Mac App Store; iOS is irrelevant (the iOS/Android folders under `desktop/build` are Wails template leftovers).

What the app is today: a Wails 3 app (Go + WebView), Developer ID signed and notarized with the hardened runtime, **no App Sandbox, no entitlements on the app itself** (`desktop/build/darwin/` has no `.entitlements`; the release job only passes entitlements to the notifier helper).
Its job is to wire notification hooks into *other tools'* config folders and to run those tools' engines.
Apple's Mac rules are written against exactly that.

## Blockers, worst first

Guideline text below is quoted from Apple's [App Review Guidelines](https://developer.apple.com/app-store/review/guidelines/), fetched 2026-12-09.

| # | Blocker | Rule | Where it bites in the code | Fixable? |
|---|---|---|---|---|
| 1 | **App Sandbox is mandatory, and the app edits other apps' files.** | 2.4.5(i) "must be appropriately sandboxed"; 2.5.2 "may not read or write data outside the designated container area". | `engine.AgentDir` resolves `~/.claude`, `~/.codex`, `~/.config/opencode`, `~/.gemini`, Cursor's profile; `setup/*.go` and `settings/*.go` write them. The uninstaller (`build/darwin/uninstall.sh`) moves those folders and the app to the Trash. | Only with temporary-exception entitlements (`files.home-relative-path.read-write`). Forum reports say App Review usually rejects them, even read-only. **High risk, not certain.** Alternative: the user picks each folder once in an open panel (security-scoped bookmark); dot-folders are hidden in that panel, so it is clumsy. |
| 2 | **Running the user's own CLIs.** | 2.5.2 "execute code which introduces or changes features"; sandbox rules for child processes. | `setup/claude.go:46` finds `claude` on PATH, `~/.local/bin`, `/opt/homebrew/bin` and runs `claude plugin ...`. A child process inherits the sandbox, so I expect this to break even with exceptions (not tested). | No. The Claude setup path has to go. |
| 3 | **Code installed outside the bundle.** | 2.4.5(ii) "cannot install code or resources in shared locations"; 2.4.5(iv) "may not download or install ... additional code, or resources". | The engine's managed runtime copies the notifier helper app into `~/Library/Application Support/agent-notifications` and registers it with the system (`desktop/setup/engine.go`, `engine-bundle.sh`). Other agents' hooks then call the engine binary from there. | Only by redesign: hook binary and helper live inside the sandbox container or app group. Then outside agents cannot easily call them. |
| 4 | **Self-updater.** | 2.4.5(vii) "must use the Mac App Store to distribute updates; other update mechanisms are not allowed". | `desktop/update.go` (Wails updater, feed on GitHub releases). | **Easy.** It is already off unless the `release=yes` ldflag is set; a store build leaves it off and hides the "Check for updates" button. |
| 5 | **Helper entitlements.** | Sandbox inheritance; signing. | `swift-notifier/entitlements.plist` sets `automation.apple-events` and a time-sensitive notification entitlement. The helper and both engine binaries (arm64/amd64) would each need sandboxing and re-signing. | Doable, extra work. Apple-events needs a scripting-targets exception, another review risk (used for terminal focus). |
| 6 | **Third-party trademarks in the UI.** | 5.2.1 (no protected third-party material without permission). | `frontend/src/icons.ts` ships the Claude Code, Codex, OpenCode, Cursor, Gemini CLI, Qoder, Pi and Antigravity logos (`THIRD_PARTY_NOTICES.md`). | Medium risk. Replace with generic glyphs or get permission. |
| 7 | **GPL-3.0-or-later and the store terms.** | Not an Apple review rule; Apple's page has no open-source clause. The risk is a copyright holder's takedown (VLC and GNU Go precedents, 2010-11; the FSF argued store terms conflict with the GPL). | `NOTICE` and `COPYING`: this is a modified version of 777genius' GPL work. `git shortlog`: about 349 of about 2,990 commits are yours; the rest is upstream. You cannot grant yourself a store exception to code you do not own. | Unsettled law, so I call it a risk, not a ban. Fix would be upstream consent or rewriting the engine part. |

Smaller points: the app needs `LSApplicationCategoryType`, a privacy policy URL and App Store Connect privacy answers (it sends usage analytics in release builds: `usage.go`, GA4); CI would need Apple Distribution and Mac Installer certificates, a provisioning profile and `productbuild`, because `desktop-release.yml` signs with Developer ID only; `uninstall.sh` and the "move to Trash" flow cannot exist in a store build (2.4.5(ii) forbids running outside installers).

## The only plausible store edition (one paragraph, not a plan)

A sandboxed "viewer and sounds" app: the user grants each agent folder once through an open panel (stored as a security-scoped bookmark), a sandboxed hook binary writes events into an app-group container, and the helper posts the notification. Claude CLI setup, the managed runtime, terminal focus, the uninstaller and the updater are all removed. That app can show settings and play sounds, but it cannot install the hooks that make notifications happen, so a new user gets a screen of controls and no chimes. That fails the app's core purpose.

## What you already have that the store would give you

Discovery is the only thing you do not have. Trust (notarization + Gatekeeper pass), install (DMG) and updates (signed feed, in-app updater) are already covered by direct distribution.

## What I did not verify

- No sandboxed build was attempted; items 2, 3 and 5 are reasoned from the code and Apple's wording, not tested.
- 5.2 text came from a summarised fetch, not verbatim. Check it before relying on it.
- Whether App Review would grant the home-relative exception for a notification tool: forum evidence only, no official policy.
- GPL conflict: reasoned from 2010-11 precedent; I found no current Mac App Store GPL-3.0 ruling.

---

## Question 1 of the grilling

:::question
Why do you want Agent Chime on the Mac App Store?

The store build would be a stripped, sandboxed app that cannot install hooks into the agents (blockers 1 to 3), so it would not play chimes for a new user. You already have signed, notarized direct downloads with a signed updater. The answer decides whether I look at a reduced store edition at all or at cheaper ways to get the same thing.

- [ ] Discovery: people search the store for this kind of tool — Direct distribution plus a Homebrew cask and a landing page reach people more cheaply
- [ ] Trust: users expect the store badge — Notarization already gives the "verified developer" prompt
- [ ] Updates: no manual downloads — The in-app updater already covers this
- [ ] Not sure yet, I just wanted to know if it is possible

Recommended: Not sure yet, I just wanted to know if it is possible
:::
