# Agent Chime: design and build sign-off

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
