# Release workflow

The steps are in the `releasing-agent-chime` skill. Gotchas when editing `.github/workflows/desktop-release.yml` or the build:

- **The macOS job runs with `working-directory: desktop`.** Paths in its steps are relative to `desktop/` (`cp build/darwin/uninstall.sh …`, not `desktop/build/…`). A wrong path fails the release build, and only a dry run shows it.
- **Release builds use `-trimpath`, so `go version -m` shows no ldflags.** The run log proves only that the flag was passed (the secret shows masked as `***`); `TestLdflagsXNamesExist` proves the name exists, since the linker ignores an unknown `-X` name.
- **The app release is never a pre-release:** the updater reads only the latest full release. Engine releases are `--prerelease --latest=false`, or they take Latest from the app.
- **Zip signed bundles with `zip -qryX`.** `ditto -k` breaks the helper's signature.
- **Deleting a workflow:** grep scripts and docs for its path first.
