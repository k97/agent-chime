// Package soundassets embeds the repository's built-in notification cues
// (CC0 copies; see packs/CREDITS.md). The Qoder native package copies these exact bytes without
// reading ambient user paths or changing the shared runtime's ownership.
package soundassets

import "embed"

// Builtins contains the five built-in MP3 files.
//
//go:embed *.mp3
var Builtins embed.FS
