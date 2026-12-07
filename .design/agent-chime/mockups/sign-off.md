# Agent Chime: design and build sign-off

## Agent picker (2026-12-07)

Open `index.html` and tick "First-launch agent picker" (the Picker menu and "Original installed" change its state), or choose Preferences for the same list as an Agents group. These are macOS WebKit renders with invented data. Agents are ticked and set up together with one Set up button; Remove stays in Preferences only.

![First launch, light](shots/picker-first-light.png)

![First launch, dark](shots/picker-first-dark.png)

![Agents group at the top of Preferences, dark](shots/picker-prefs-dark.png)

![Results after Set up, dark](shots/picker-results-dark.png)

![Original installed, dark](shots/picker-original-dark.png)

**Copy.** Copy marked (given) came from the owner; the rest was proposed and approved by the owner on 2026-12-07.

| Where | Text |
| --- | --- |
| First-launch title (given) | `Choose your agents` |
| First-launch line under the title (proposed) | `Agent Chime sets up the agents you tick. You can change this later in Preferences.` |
| Buttons (given) | `Set up`, `Not now` |
| Button after the results (proposed) | `Done` |
| Preferences group heading (given) | `Agents` |
| Row state | `Found on this Mac`, `Not found on this Mac`, `Set up by Agent Chime`, `Setting up…` (given) |
| Row state, original installed | `Set up by another installation. Agent Chime leaves it as it is.` (given) |
| Line under the list, original installed (proposed) | `You can still change sounds and delivery in Agent Chime.` |
| Remove button, Preferences only | `Remove` (the app's existing word) |
| Row state, agents the app cannot set up yet | `Not available yet` (owner's answer) |
| Closing button, original installed | `Continue` instead of `Not now` (owner's answer) |
| Results (proposed; the first two follow the plan's strings, the third is new) | `Codex is set up. In Codex, open /hooks, trust the Agent Chime entries, then start a new session.` / `OpenCode is set up. Restart OpenCode.` / `Gemini CLI was not set up. Its settings folder was not found.` |
| Windows rows (given, not drawn) | `Setting up agents from the app is not available on Windows yet.` |

**Drawn:** the seven rows (Codex, OpenCode, Gemini CLI, then Claude Code, Qoder, Cursor CLI and Pi greyed out); first launch (ready, setting up, results), Preferences group (ready, with one agent set up and Remove offered), original installed (first-launch layout; Preferences shows the same rows with the checkbox on). Agent logos are the ones the app already shows. In the results, a done line has a green tick, a needed step in the agent an info mark, and an error a warning triangle.

**Not drawn:**

- Windows: every row shows the Windows line above, Set up is disabled, `Not now` still closes the first-launch screen.
- A build with no engine inside: same as Windows with the existing reason text.
- Results inside Preferences and a setting-up state inside Preferences: they use the same rows as first launch; the mockup menu shows them.
- Remove in progress and its result line.

**Answered by the owner on 2026-12-07 (owner's answer):**

- Is this the agent picker to build? [x] "Yes, build it like this".
- Is the proposed copy right? [x] "Yes" (the line under the title, the result lines, `Done`, and "You can still change sounds and delivery in Agent Chime.").
- Should rows for agents the app cannot set up yet appear? [x] "Yes, greyed out with 'Not available yet'". After Codex, OpenCode and Gemini CLI the list shows Claude Code, Qoder, Cursor CLI and Pi, each greyed out with `Not available yet` and a tick box that cannot be used.
- Can an agent that is `Not found on this Mac` be ticked? [x] "No, it cannot be ticked". Its tick box is disabled.
- When the original is installed, the closing button says `Continue` instead of `Not now`; Set up stays disabled (owner's answer).

The shots above were retaken after these answers. At first launch the three agents are drawn as found, so that all three can be ticked and the results show three lines; `Not found on this Mac` is drawn in Preferences (Gemini CLI). The mockup lifts the window height so the longer list is not cut off.

## Delivery view and launch screen (2026-12-05)

Note (2026-12-07): the Delivery screenshots below are stale. The screen is now called Routing, with Timing, Filters and Channels tabs and a "Settings for" menu; open `routing.html` for its sketch. The launch screen shots still stand. The answers below are kept as they were given; the two `tuning-2` icons were approved later and are now the Routing sidebar icon.

Open `index.html` and choose Delivery, or tick "Starting screen". These are macOS WebKit renders with invented data.

![Delivery, All tab, light](shots/delivery-all-light.png)

![Delivery, All tab, dark](shots/delivery-all-dark.png)

![Delivery, Claude Code tab, light](shots/delivery-claude-light.png)

![Delivery, Claude Code tab, dark](shots/delivery-claude-dark.png)

![Delivery at window height](shots/delivery-window-light.png)

![Delivery, narrow window, All tab](shots/delivery-all-narrow-light.png)

![Delivery, narrow window, Claude Code tab](shots/delivery-claude-narrow-dark.png)

![Custom webhook with Choose events open, a named branch rule being added, one event off](shots/delivery-webhook-custom-dark.png)

![Launch screen, light](shots/launch-light.png)

![Launch screen, dark](shots/launch-dark.png)

:::question
Is this the Delivery page to build?

- [x] Yes, build it like this
- [ ] Yes, with the changes in my comments
- [ ] No, try again

Recommended: Yes, build it like this
:::

**Answered by the owner on 2026-12-05 (owner's answer):**

- Is this the Delivery page to build? "Yes, build it like this".
- The webhook events: "Fold the events under a "Choose events" line that opens on click".
- Is this the launch screen to build? "Yes, build it like this".
- How long the launch screen stays: "Only while the app is loading".

The All tab renders above were retaken after the events were folded.

**Still open (not answered):**

- Whether to download the two Solar icons. Delivery keeps `cloud-linear`, and nothing was downloaded.

:::question
Is this the launch screen to build?

It uses the app's own icon, the name, "Starting…" and the system's progress bar.

- [x] Yes, build it like this
- [ ] Yes, with the changes in my comments
- [ ] No, try again

Recommended: Yes, build it like this
:::

:::question
How long should it stay?

- [x] Only while the app is loading
- [ ] At least one second

Recommended: Only while the app is loading
:::

:::question
May I download two more Solar icons (`tuning-2-linear` and `tuning-2-bold`) for Delivery?

Until then Delivery uses the cloud icon, which "API overloaded" also uses.

- [ ] Yes, download them
- [ ] No, keep the cloud

Recommended: Yes, download them
:::

## First design round

Open the mockup (`index.html`, the third file here), or look at the macOS WebKit renders:

![Sounds, light](shots/light.png)

![Codex tab, dark, with an override and a missing file](shots/dark-codex.png)

![Setup](shots/setup.png)

![Narrow window](shots/narrow.png)

:::question
Is this the design to build?

Colors, spacing and corner shapes follow Dropbox's published design tokens, icons are from the Solar set, and controls are the system's own where they exist. Dropbox's fonts and logo are not ours to use, so text is in the system font. On Windows the on/off switches appear as checkboxes.

- [ ] Yes, build it like this
- [ ] Yes, with the changes in my comments
- [ ] No, try again

Recommended: Yes, build it like this
:::

:::question
Does "native controls" mean what I built here?

The app is a web view, as you chose earlier. I use its built-in switches, menus and sliders plus the system's title bar and file dialog. Real AppKit and WinUI widgets would mean two separate native apps instead.

- [ ] Yes, this is what I meant
- [ ] No, I want fully native apps, even if it means replanning

Recommended: Yes, this is what I meant
:::

:::question
What should wait for the other five agents (Pi, Qoder, OpenCode, Gemini CLI, Cursor CLI)?

Their app screens are on the TODO list. Telling them to keep quiet from chat is still planned for milestone 2, because you earlier asked for that on all seven.

- [ ] Only their app screens wait
- [ ] Their screens and their quiet-by-chat both wait

Recommended: Only their app screens wait
:::

:::question
Start development once this is approved?

Two agents build the engine additions and the app skeleton side by side, then two more build the logic, then one builds the screens. Each task is reviewed before it is merged. The plan's section 8 has the order. I commit as I go and push only to your fork.

- [ ] Yes, start
- [ ] Wait, I will say when

Recommended: Yes, start
:::
