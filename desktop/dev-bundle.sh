#!/bin/sh
# Builds bin/agent-chime.dev.app (macOS): the DEV icon and the agentation annotation toolbar.
# Builds only; it launches nothing. Run bin/agent-chime.dev.app/Contents/MacOS/agent-chime.
# agentation is PolyForm Shield: it must never reach a build that ships, so frontend/dist is
# rebuilt for production on exit, and bin/agent-chime is left alone.
set -eu
cd "$(dirname "$0")"
PATH="$PATH:$(go env GOPATH)/bin"
app=bin/agent-chime.dev.app
tmp=$(mktemp -d)

restore() {
	rm -rf frontend/dist "$tmp" bin/agent-chime-dev
	env -u VITE_AGENTATION wails3 task common:build:frontend >/dev/null
}
trap restore EXIT

# Task refuses to embed agentation on any path, so this one build happens outside it. The
# checked Task build first installs dependencies and generates bindings.
env -u VITE_AGENTATION wails3 task common:build:frontend
VITE_AGENTATION=1 PRODUCTION=true npm --prefix frontend run -s build
# Mirrors darwin:build:native (build/darwin/Taskfile.yml); keep the two in sync.
mkdir -p bin
GOOS=darwin CGO_ENABLED=1 MACOSX_DEPLOYMENT_TARGET=12.0 CGO_CFLAGS=-mmacosx-version-min=12.0 \
	CGO_LDFLAGS=-mmacosx-version-min=12.0 \
	go build -tags production,private_mac_apis -trimpath -buildvcs=false -ldflags="-w -s" -o bin/agent-chime-dev

# Compiled under the asset name appicon, so Info.dev.plist needs no change.
cp -R build/appicon-dev.icon "$tmp/appicon.icon"
wails3 generate icons -iconcomposerinput "$tmp/appicon.icon" -macassetdir "$tmp" >/dev/null

rm -rf "$app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
cp "$tmp/icons.icns" "$tmp/Assets.car" "$app/Contents/Resources/"
mv bin/agent-chime-dev "$app/Contents/MacOS/agent-chime"
cp build/darwin/Info.dev.plist "$app/Contents/Info.plist"
xattr -cr "$app"
codesign --force --deep --sign - "$app"
codesign --verify --deep --strict "$app"
echo "Built $app"
