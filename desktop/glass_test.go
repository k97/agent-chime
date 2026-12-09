package main

import (
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// The page goes see-through (html.glass, from ?glass) only where a material is behind it: macOS when the web view
// can be transparent (-tags private_mac_apis), Windows 11 with Mica. Linux and an untagged macOS build keep a solid page.
func TestGlassOnlyOverAMaterial(t *testing.T) {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		t.Fatal("no build info")
	}
	var tags []string
	for _, s := range info.Settings {
		if s.Key == "-tags" {
			tags = strings.Split(s.Value, ",")
		}
	}
	switch runtime.GOOS {
	case "darwin":
		if want := slices.Contains(tags, "private_mac_apis"); hasGlass() != want {
			t.Errorf("hasGlass() = %v with tags %q, want %v", hasGlass(), tags, want)
		}
	case "windows": // depends on the Windows build; nothing to pin here
	default:
		if hasGlass() {
			t.Errorf("hasGlass() on %s, want false", runtime.GOOS)
		}
	}

	o := application.WebviewWindowOptions{URL: "/"}
	withGlass(&o)
	if o.URL != "/?glass" || o.Mac.Backdrop != application.MacBackdropTranslucent ||
		o.BackgroundType != application.BackgroundTypeTranslucent || o.Windows.BackdropType != application.Mica {
		t.Errorf("withGlass: %q %v %v %v", o.URL, o.Mac.Backdrop, o.BackgroundType, o.Windows.BackdropType)
	}
}
