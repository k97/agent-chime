//go:build darwin && private_mac_apis

package main

// This build makes the web view transparent (a private WebKit property), so the sidebar material shows through.
func hasGlass() bool { return true }
