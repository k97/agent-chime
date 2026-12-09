package main

import "github.com/wailsapp/wails/v3/pkg/w32"

// Mica needs Windows 11 22H2 (build 22621), the check Wails itself makes; older Windows would get a blur-behind instead.
func hasGlass() bool { return w32.SupportsBackdropTypes() }
