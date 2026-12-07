package main

import (
	"context"
	"errors"

	"github.com/777genius/agent-notifications/internal/logging"
	"github.com/wailsapp/wails/v3/pkg/updater"
	"github.com/wailsapp/wails/v3/pkg/updater/providers/endpoint"
)

// updateFeed is the signed update manifest of the latest GitHub release.
const updateFeed = "https://github.com/k97/agent-chime/releases/latest/download/manifest.json"

// updatePublicKey is the public half of the release signing key (PEM). While it is
// empty no build updates itself: an unsigned update is never installed.
const updatePublicKey = `-----BEGIN PUBLIC KEY-----
MCowBQYDK2VwAyEACqBstvkfBZwCwuKiKeySq3vweDtGD5yAtQ/p+H/V5H4=
-----END PUBLIC KEY-----`

// release is "yes" only in builds made for a release (-ldflags "-X main.release=yes"),
// so a development build never replaces itself with a published one.
var release string

// initUpdates switches updating on for a release build that has a key, and reports whether it did.
// There is no check interval: the updater would open its window on every tick.
func initUpdates(u *updater.Updater, release, key string) (bool, error) {
	if release != "yes" || key == "" {
		return false, nil
	}
	feed, err := endpoint.New(endpoint.Config{URL: updateFeed})
	if err != nil {
		return false, err
	}
	err = u.Init(updater.Config{CurrentVersion: version, Providers: []updater.Provider{feed}, PublicKey: []byte(key)})
	return err == nil, err
}

// CheckForUpdates opens the update window, which checks, downloads and installs.
func (a *App) CheckForUpdates() error {
	if !a.updates {
		return errors.New("This build does not update itself yet.")
	}
	go func() { // the window shows progress and errors; the page does not wait
		if err := a.app.Updater.CheckAndInstall(context.Background()); err != nil {
			logging.Warn("update: %v", err)
		}
	}()
	return nil
}
