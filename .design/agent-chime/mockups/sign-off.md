# Agent Chime: design and build sign-off

## Delivery view and launch screen (2026-12-05)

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

**Answered by the owner on 2026-12-05 (Plannotator):**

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
How long should the launch screen stay?

- [x] Only while the app is loading
- [ ] At least a moment, so it is not a flash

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
