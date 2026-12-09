//go:build !windows && !(darwin && private_mac_apis)

package main

// No material behind the page: Linux, and a macOS build without -tags private_mac_apis, whose web view stays opaque.
func hasGlass() bool { return false }
