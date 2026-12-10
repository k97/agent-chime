---
name: releasing-agent-chime
description: Use when releasing, tagging or publishing a new Agent Chime desktop version (chime-v tags), running a signed dry run on a chime-dryrun branch, or checking that a published release reaches the in-app updater.
---

# Releasing Agent Chime

## Overview

A `chime-v<version>` tag builds a signed, notarised **draft**; publishing the draft ships the update to every installed app. The workflow cannot show its own mistakes before the tag, so every release starts with a dry run whose artifact you inspect **without opening the app**.

Stop for the owner's yes at each **[owner]** step. Everything else you may do.

## Steps

1. **Bump** on a clean, up-to-date main: the version in `desktop/version.go`, `desktop/build/config.yml`, `desktop/build/darwin/Info.plist` and `desktop/frontend/src/about.ts` (`TestVersionCopies` keeps them equal); in `desktop/CHANGELOG.md` turn `[Unreleased]` into `[<version>] - <date>` above a new empty `[Unreleased]`. That section becomes the notes in the in-app update window and on the release page, and the tag freezes them, so it must be final here. Ask the owner to run `/gen-release-notes` before this commit; Claude cannot invoke it. One local commit; run the Verification commands in `desktop/AGENTS.md`. Pre-release *versions* such as `0.1.0-alpha.5` are fine; it is the GitHub pre-release *flag* that must stay off.

   1b. **Performance checkpoint.** This runs on every release, including urgent ones. Run the four steps under "Release checkpoint" in `docs/agent-chime-performance.md`:
   - the diff lens since the previous tag;
   - the bundle size against the budgets;
   - the idle footprint of the installed release;
   - a new row in the findings log.

   A new poll, listener, goroutine, child process, HTTP call, cache or written file with no budget line or test blocks the dry run. So does a broken budget, unless the owner grants a written exception. If the checkpoint changes code, bump again.
2. **[owner]** **Dry run** that exact commit (the yes also covers deleting the branch in step 4), so the artifact is what you tag: `git push origin <sha>:refs/heads/chime-dryrun/<name>`. Wait for `desktop release` to pass (only the `macos` job runs; the release job never runs for a branch). Never skip it: workflow mistakes surface only here.
3. **Check the artifact** (`gh run download <run> -n agent-chime-darwin-universal`, also `-n agent-chime-engine` when the engine changed). Do not launch it on your own profile.
   - `codesign --verify --strict --deep --verbose=2 <app>` passes; `spctl -a -vv <app>` says `Notarized Developer ID`; `xcrun stapler validate` on the disk image.
   - The bundle holds the engine, helper, hook wrappers, sounds and `Contents/Resources/uninstall.sh` (mode 755); `agent-chime-uninstall.sh` beside it is identical to `desktop/build/darwin/uninstall.sh`.
   - The run log shows `main.gaSecret=***`, which proves only that the flag was passed (`-trimpath` leaves the binary no proof). `TestLdflagsXNamesExist` proves the name exists.
   - Engine artifact, if any: `shasum -a 256 -c checksums.txt` is all OK.
4. Delete the branch: `git push origin --delete chime-dryrun/<name>`.
5. **[owner]** Push main, then `git tag chime-v<version>` on the bump commit and push the tag. The workflow refuses a tag that differs from `version.go`.
6. Wait for both jobs. The draft has the disk image, zip, `manifest.json` and `agent-chime-uninstall.sh`, with the CHANGELOG section as notes. The release job fails if the CHANGELOG has no section for the version.
7. **[owner]** Publish: `gh release edit chime-v<version> --draft=false --latest`. **Never `--prerelease`**: the updater reads only `releases/latest`.
8. **Verify what the updater sees**: `gh api repos/{owner}/{repo}/releases/latest --jq .tag_name` is the new tag; download `releases/latest/download/manifest.json` and the zip; the manifest's `version` equals the new one; its `notes` is not empty; its artifact `size` equals the zip's byte count, and its `digest` (base64, not hex) equals `openssl dgst -sha512 -binary <zip> | base64`.
9. **[owner]** In-app update from the previous version (About > Check for updates). It replaces the owner's installed app.

## Engine releases

The release job also drafts `v<plugin version>` when that tag is new. It must stay `--prerelease --latest=false`, or it takes Latest from the app and updates break. Ask the owner before publishing it, and whether the `claude-marketplace` branch should move to the release commit.

## Common mistakes

| Mistake | Effect |
|---|---|
| Tag without a dry run | A broken workflow path (steps run in `desktop/`) fails the release itself |
| "Run passed" taken as the check | Missing script or bad signature ships |
| Publishing as pre-release, or engine as Latest | Installed apps never see the update |
| Notes edited only on the release page after tagging | The update window still shows the CHANGELOG text written into `manifest.json` at tag time |
| Dry-run branch left behind | Each push re-runs a signed build |
| Performance checkpoint skipped because "the dry run is green" | A green build says nothing about a poll, leak, timeout or cache. The 30 s update timeout shipped in alpha.8 that way |
| Checkpoint run on the new build by launching it on the owner's profile | Not allowed. Measure the installed release, and cover new code with the diff lens and tests |
