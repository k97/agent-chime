//go:build darwin && production && !private_mac_apis && !ios && !server

package main

// A macOS production build without -tags private_mac_apis would ship a flat sidebar: Wails' public build makes the
// web view transparency call a no-op. build/darwin/Taskfile.yml and dev-bundle.sh pass the tag; this stops a build
// path that forgets, at compile time ("undefined: ..."), so it cannot regress unnoticed.
var _ = macOSProductionBuildsNeedTagPrivateMacAPIs
