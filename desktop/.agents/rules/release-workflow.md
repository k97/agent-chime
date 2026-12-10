# Release workflow

The steps are in the `releasing-agent-chime` skill. Gotchas when editing `.github/workflows/desktop-release.yml` or the build:

- **The macOS job runs with `working-directory: desktop`.** Paths in its steps are relative to `desktop/` (`cp build/darwin/uninstall.sh …`, not `desktop/build/…`). A wrong path fails the release build, and only a dry run shows it.
- **Release builds use `-trimpath`, so `go version -m` shows no ldflags.** The run log proves only that the flag was passed (the secret shows masked as `***`); `TestLdflagsXNamesExist` proves the name exists, since the linker ignores an unknown `-X` name.
- **The app release is never a pre-release:** the updater reads only the latest full release. Engine releases are `--prerelease --latest=false`, or they take Latest from the app.
- **Zip signed bundles with `zip -qryX`.** `ditto -k` breaks the helper's signature.
- **Deleting a workflow:** grep scripts and docs for its path first.
- **One icon source for the app and its alerts:** `swift-notifier/scripts/build-app.sh` compiles `desktop/build/appicon.icon` into the helper's `Assets.car` (needs actool 27+), and the release job fails if it has no `appicon`. Change the icon only in `appicon.icon`.
- **Performance checkpoint before every dry run:** run the "Release checkpoint" steps in `docs/agent-chime-performance.md`. A green build proves nothing about polls, leaks, timeouts or caches. alpha.8 shipped with an update download capped at 30 s by Wails' default HTTP client.
- **Every HTTP client needs a finite total timeout sized for its largest body, plus a header timeout.** Every file the app, helper or engine writes needs pruning or an `uninstall.sh` entry.
- **Update-window notes come from `desktop/CHANGELOG.md`:** the release job copies the `## [<version>]` section into `manifest.json` (`-notes-file`) and the draft's body, joining wrapped bullet lines, because the window's renderer ends a list item at a wrapped line. The `macos` job fails a dry run if the section is missing. No nested lists: joining would flatten them. Without `notes` the window says "No release notes provided."
