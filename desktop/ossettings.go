package main

// osSettingsCommand names the command that opens the system notification
// settings; an empty name means the system has none.
func osSettingsCommand(goos string) (string, []string) {
	switch goos {
	case "darwin":
		return "open", []string{"x-apple.systempreferences:com.apple.Notifications-Settings.extension"}
	case "windows":
		return "rundll32", []string{"url.dll,FileProtocolHandler", "ms-settings:notifications"}
	}
	return "", nil
}
