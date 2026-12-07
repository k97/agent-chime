# Routing screen (the Delivery screen, redesigned)

Status: approved and built. The build plan is `docs/superpowers/plans/2026-12-07-routing-screen.md`. The spec was corrected once during the plan check: "Open settings file" stays hidden for Pi with its own settings file, and the overflow check uses `main`, not the document. Revisions 1 to 3 each got "Needs answers" from an independent plan check; the reports are kept out of the repo. Sketch: `.design/agent-chime/mockups/routing.html` (throwaway; its Tab style switch also shows the rejected segmented look).

**What approval covers.** This document is the design. Approving it lets a build plan be written from it; the build plan is checked and approved separately, and no app code is written before that.

Builds on the 2026-12-05 design update plan, which defined the Delivery page and the key-to-agent table in `desktop/settings/delivery.go`.

## Intent

The sidebar item "Delivery" is the code's word for the notification paths. A person using Agent Chime does not think "delivery"; they think when it pings me, what gets through and where it reaches me. Today the screen is one long page of twelve controls, then mute rules, then webhooks, under a row of agent tabs. The owner wants the screen renamed for what it means to the user, grouped by function with tabs, and per-agent handling treated differently from the function groups. Their reference is the Spades Audio "Preferences" screen: pill tabs with icons, grouped rows below.

## Decisions (owner)

1. Function groups are **pill tabs with icons**: **Timing · Filters · Channels**. (Pill chosen over segmented after comparing both.)
2. The agent is chosen from a **"Settings for" menu** ("All agents ▾"), replacing the agent tabs. Choosing an agent redraws the tabs with that agent's values, as the agent tabs do today. Consequences accepted: the menu does not show agent logos, and nothing on All agents shows which agents hold overrides (the dot only appears once an agent is chosen).
3. The sidebar word is **not "Notifications"** (the whole app is about notifications). **Routing** is the working name; the owner leans to it and has not finalised it.
4. On All agents, the first group of Filters ends with a pointer row, "Claude Code has more filters. **Show Claude Code**", above the Mute rules. It switches the menu. (The owner's chosen example said "3 more"; the number is dropped because it would drift from the Go table.)
5. **Each tab answers one question** and rows go where that question puts them: Timing = how long it waits; Filters = what gets through; Channels = where it shows up. The Filters heading is "What gets through". The two cooldowns stay on Timing.
6. A tab the chosen agent has **no rows on is not drawn**; if it was the shown tab, the first drawn tab is shown.
7. When an agent is chosen, a tab holding at least one of that agent's overrides carries a **dot**, with a text label for screen readers ("Timing, 1 setting only for Codex").
8. Five Solar icons were approved and fetched: `clock-circle-linear` (Timing), `filter-linear` (Filters), `plain-linear` (Channels), `tuning-2-linear` and `tuning-2-bold` (sidebar, idle and selected). They are in `.design/agent-chime/mockups/solar-icons.json` (the only tracked file changed so far).

## Calls made without the owner (change any)

- Rows an agent ignores are not drawn (today's rule). Mute rules and webhooks are All-agents only.
- **What an agent tab says in place of mute rules and webhooks.** Webhooks: where the agent reads the shared settings file, "Webhooks are set for all agents. Switch to All agents." Where it does not (Pi set up with its own settings file, `SharedFile` false, as `openable()` in `deliveryrows.ts` tests), the line says "Pi uses its own settings file; webhooks are set there." and "Open settings file" stays hidden there, as today (`openable()`; the app can only open the shared file). Mute rules: the same "set for all agents" line only for Claude Code, Codex and Qoder, the agents that obey mute rules; nothing for Pi.
- **"Not Pi." captions** on All agents under `subagentAlerts` and the two cooldowns. The old group heading "Claude Code, Codex and Qoder" was the only sign that Pi ignores them; this keeps it, the way `clickToFocus` already says "Not Qoder." (`deliveryrows.ts:70`).
- The notices "Gemini CLI, Cursor CLI and OpenCode ignore these and always notify at once." (the existing wording, `deliveryrows.ts:167`) and "Pi/Cursor CLI uses another settings file, so changes here don't reach it." appear on All agents under the tab bar, on every tab.
- **Menu and tab bar while the screen loads.** Today the agent control is drawn only once the installed engines are known (`delivery.ts:98`); the menu keeps that. The tab bar is drawn only when settings are shown, so not while loading ("Loading settings…"), nor on the observer box or a load error.
- "Open settings file" stays under every tab where it is drawn today (not for Pi with its own settings file).
- Only labels change. `delivery` stays as the view key, in the Go service, files, comments and settings keys, so saved settings are untouched. The heading and the nav label are two literals (`delivery.ts`, `main.ts`).
- The tab bar is built from **styled radio buttons in a fieldset** (name `delivery-section`, legend "Section"), the same pattern Sounds uses for its agent tabs, not an ARIA tablist. The new state is called `section` in the code, because `tabs()` and the checks' `tab()` already mean agents. It looks like the sketch. Arrow keys, `change()` routing and focus restore then work as for the agent radios today, with no new keyboard code and no new export for `launch.check.ts`'s stub of `./delivery`. Trade-off: a screen reader announces a radio group, not tabs, and there is no tab-panel link. The sketch uses ARIA tabs only to draw the look.
- The agent menu is a `<select name="delivery-agent" data-act="scope">`: the name keeps `change()` routing, and `data-act` is what lets `main.ts`'s focus restore (line 140: only `data-act`, `data-key` and `input[name][value]`) find it after a redraw. Its first option reads "All agents" (the old tab label for `""` is "All", `sounds.ts:25`).
- **Focus after the two in-page links** ("Show Claude Code", "Switch to All agents"): they disappear on redraw, so each sets `ctx.focus = '[data-act="scope"]'` and focus lands on the menu.
- The shown section is not remembered across restarts (the agent still is, as today). It is kept in memory while the app runs and is not reset by an agent change: only the display falls back to the first drawn tab when the chosen agent has no rows on that section, so choosing All again shows the section last picked.
- **Typed numbers and drafts on a section switch.** A valid number typed and not yet saved is saved when another section is chosen, because the click leaves the field and the field's existing leave-the-field save runs (`delivery.ts:189-223`); that depends on the web view blurring the field when a pill is clicked, which is checked by hand (criterion 5). A refused number (not a whole number, or above 25 for the delay) reverts to the stored value; its "Not saved" note goes when another section is chosen, so the person then sees only the reverted value. The add-rule draft behaves as today: kept until a rule is added, and not cleared by an agent change. The pending Telegram service is cleared by an agent change (`open()` clears `typed`), as today.
- Headings above the groups: "How long it waits" (Timing), "What gets through" (Filters), "On this computer" (Channels: banner, click to return, terminal bell), then the existing "Mute rules" and "Webhooks".
- A key missing from the key-to-section map is drawn on Filters rather than dropped (`sectionFor` in `deliveryrows.ts`). Go and the frontend ship together, and a check still asserts that every key the fixture returns has a section.

## Tab contents

| Tab | Rows (existing keys) |
| --- | --- |
| Timing | `delaySeconds`, `questionCooldownAfterTask`, `questionCooldownAfterAny` |
| Filters | `onlyWhenUnfocused`, `muteWhenDisplaySleeps`, `subagentAlerts`, `textReplyAlerts`, `agentStartedAlerts`, `teamMode`; on All also the mute rules and the pointer row |
| Channels | `clickToFocus`, `replaceBanner`, `terminalBell`; on All also Webhooks |

Which agent and system gets which row is unchanged (`desktop/settings/delivery.go`, `DeliveryKeys`). Resulting tabs (macOS): All, Claude Code, Codex and Qoder show three; Pi shows Filters and Channels (no delay or cooldowns); Qoder and Windows can have one row on a tab.

## Goals / non-goals / anti-goals

- Goals: the three-tab layout, the scope menu, the rename, the pointer row, the override dot, hiding empty tabs, light and dark, keyboard use.
- Non-goals: any change to what is saved or how (`LoadDelivery` / `SaveDelivery`), new settings, a rename of the Go service or keys, other screens, a remembered tab, Windows packaging.
- Anti-goal: a saved setting that changes meaning, or a setting the person had before that can no longer be reached or is wrongly described.

## Approaches considered

- Tab look: pill (chosen; the owner's reference, and unlike Sounds' agent tabs, which pick an agent rather than a section) or segmented (what Sounds uses; smaller change).
- Tab element: styled radios (chosen) or a real tablist (more new keyboard and focus code).
- Per agent: scope menu (chosen; reuses the existing per-agent load and save), a by-agent overview list (needs a new per-agent override count from Go), or a per-row "customise per agent" disclosure (busy rows). The dot is the cheap overview.
- Row grouping: by the question each tab answers (chosen) or the first sketch's grouping (Timing five rows, Filters one).
- Name: Notifications (rejected), Routing, Rules, Triggers, Alerts (the owner said "doesn't work" to a first question that offered it). A reviewer notes "Routing" is networking jargon; the owner leans to it anyway.

## Where the change lands (under `desktop/frontend` unless noted)

1. `src/main.ts`: nav label "Delivery" → "Routing", icon `tuning-2-linear`; `src/delivery.ts`: heading; `src/icons.ts`: the five icons, copied by hand from `solar-icons.json` (its header says generated, but no generator exists).
2. `src/deliveryrows.ts`: a key→section map and the section list; `deliveryHTML` draws the tab bar and only the shown section; `sharedOnly` and the "Claude Code, Codex and Qoder" group go; the "Not Pi." captions in `caption()`; the pointer row; the "set for all agents" and Pi own-file lines; the dot.
3. `src/delivery.ts`: the agent fieldset of radios becomes the `<select>`; a `section` variable; `change()` routes `name="delivery-section"` (a switch draws again without reading or saving) and the select; the two in-page links set `ctx.focus`.
4. `src/style.css`: pill tabs, the dot, the scope menu, a narrow-window rule; `fieldset.seg` stays for Sounds and Sessions.
5. `checks/delivery.check.ts`: 47 `delivery.render(ctx)` calls and 12 lines calling `deliveryHTML(` assume one page; each moves to name the section that holds its row, and the `name="delivery-agent" value=…` assertion (line 132) moves to the menu's options. `checks/launch.check.ts` gains the nav-label assertion.
6. Docs, at build time: `.design/agent-chime/INFORMATION_ARCHITECTURE.md` (nav entry and site map at lines 12 and 17, the "agent tabs" lines 25-26, the Delivery hierarchy at lines 43-47 whose "settings only Claude Code, Codex and Qoder share" group is deleted, and lines 90-91), `DESIGN.md` (pill tabs and scope menu in the controls table; the icon rows at lines 51-52 and 80-81; the line saying `tuning-2` is not yet approved), `mockups/sign-off.md` (its Delivery shots are stale), `mockups/index.html` (a pointer from the old Delivery view to `routing.html`), `desktop/README.md` (lines 5, 14, 17, 18), and `desktop/CHANGELOG.md` under `[Unreleased]` once the change ships.

## Success criteria (each runnable unless marked)

0. Baseline first: before any change, `cd desktop/frontend && for f in checks/*.check.ts; do node "$f" || exit 1; done` and `npm run build` pass. (Measured on 2026-12-07 on this branch: all 8 checks and `tsc --noEmit` pass; the Vite bundle step was not run.)
1. After the change, the same loop passes (CI runs it, `.github/workflows/desktop.yml:49`), with `delivery.check.ts` migrated and new assertions that: each key is drawn on exactly the section in the table and on no other, and every key the fixture returns has a section; the menu offers the same agents as the old tabs and carries `data-act="scope"`; Pi's Timing tab is not drawn and its fallback is Filters; a section switch makes no `LoadDelivery` or `SaveDelivery` call; the add-rule draft and a pending Telegram service survive a section switch, and an agent change clears the Telegram service but not the draft; webhooks and mute rules are absent on an agent scope, the mute-rules line is absent for Pi, and the webhooks line for Pi follows `SharedFile`; "Not Pi." shows under the three rows on All only; the pointer row shows on All only when Claude Code is in the menu, and the two in-page links set the focus hint to the menu; a tab shows the dot exactly when the chosen agent has an overridden field on it; the section radios are one group named `delivery-section` with one checked; no tab bar is drawn while loading, on the observer box or on a load error; a refused number's note is not shown after a section switch.
2. Rename: `launch.check.ts` asserts the nav label "Routing" in `nav.innerHTML`; `delivery.check.ts` asserts the heading "Routing"; the view key is still `delivery`.
3. `cd desktop/frontend && npm run build` passes (type check and bundle).
4. `cd desktop && go test -count=1 ./settings/` passes (CI runs `go test ./...`; the owner's `isolated` wrapper may be used locally). No Go change is planned, so this is a guard, not a test of the change.
5. By hand in the built app, light and dark (not automatic). Layout: the three tabs on All agents and Claude Code, and the two tabs on Pi, match `routing.html` for layout only (it omits the Branch menu, the Format and Chat ID rows, the notices, six of the nine webhook events and uses a different Sessions icon); at a 720 px wide window the heading, menu and tabs wrap, `main.scrollWidth <= main.clientWidth` (`main`, not the document: `body` is `overflow: hidden`), and nothing is unreachable. Keyboard: Tab reaches the menu; changing it keeps focus on the menu; arrow keys move along the tabs and keep focus on the tab; "Show Claude Code" and "Switch to All agents" leave focus on the menu. Saving: type 5 in "Wait before notifying", click Filters, click Timing again, and the field still shows 5 and the settings file has it.

## Open for the owner (do not block building)

- The final name (Routing or something close).
- Whether the old Delivery view in `mockups/index.html` is replaced by the new sketch or kept as history (this document assumes a pointer).
