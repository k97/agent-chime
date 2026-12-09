package main

// osSettingsCommand names the command that opens a pane of the system settings,
// "notifications" or "sound"; an empty name means the system has none here.
// Sound is macOS only: only macOS shows the alert volume warning.
func osSettingsCommand(goos, pane string) (string, []string) {
	switch goos + "/" + pane {
	case "darwin/notifications":
		return "open", []string{"x-apple.systempreferences:com.apple.Notifications-Settings.extension"}
	case "darwin/sound":
		return "open", []string{"x-apple.systempreferences:com.apple.Sound-Settings.extension"}
	case "windows/notifications":
		return "rundll32", []string{"url.dll,FileProtocolHandler", "ms-settings:notifications"}
	}
	return "", nil
}
