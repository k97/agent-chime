package audio

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Decodes only; no device is opened and nothing is played.
func TestSoundPacksDecodeAndAreCredited(t *testing.T) {
	root := filepath.Join("..", "..", "sounds", "packs")
	credits, err := os.ReadFile(filepath.Join(root, "CREDITS.md"))
	if err != nil {
		t.Fatal(err)
	}
	paths, err := filepath.Glob(filepath.Join(root, "*", "*"))
	if err != nil {
		t.Fatal(err)
	}
	cues := 0
	for _, path := range paths {
		if base := filepath.Base(path); base == "LICENSE" || strings.HasPrefix(base, ".") {
			continue
		}
		cues++
		rel := filepath.ToSlash(strings.TrimPrefix(path, root+string(filepath.Separator)))
		if !strings.Contains(string(credits), "| `"+rel+"` |") {
			t.Errorf("%s: no row in CREDITS.md", rel)
		}
		if _, err := os.Stat(filepath.Join(filepath.Dir(path), "LICENSE")); err != nil {
			t.Errorf("%s: pack has no LICENSE: %v", rel, err)
		}
		samples, rate, channels, err := (&Player{}).decodeAudio(path)
		if err != nil || len(samples) == 0 || rate == 0 || channels == 0 {
			t.Errorf("%s: not decodable (samples=%d rate=%d channels=%d): %v", rel, len(samples), rate, channels, err)
			continue
		}
		// The macOS notifier rejects sounds of 30 seconds or more.
		if seconds := float64(len(samples)) / float64(channels) / float64(rate); seconds >= 30 {
			t.Errorf("%s: too long: %.1fs", rel, seconds)
		}
	}
	if rows := strings.Count(string(credits), "\n| `"); cues == 0 || rows != cues {
		t.Errorf("CREDITS.md rows = %d, cue files = %d", rows, cues)
	}
}

// The built-in names are stored in user settings; their bytes come from a credited pack.
func TestBuiltInSoundsAreCreditedPackCopies(t *testing.T) {
	root := filepath.Join("..", "..", "sounds")
	credits, err := os.ReadFile(filepath.Join(root, "packs", "CREDITS.md"))
	if err != nil {
		t.Fatal(err)
	}
	for name, source := range map[string]string{
		"task-complete.mp3":   "complete.mp3",
		"review-complete.mp3": "success.mp3",
		"question.mp3":        "mention.mp3",
		"plan-ready.mp3":      "checkpoint.mp3",
		"error.mp3":           "error.mp3",
	} {
		got, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile(filepath.Join(root, "packs", "uisfx-minimal", source))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s: not a copy of uisfx-minimal/%s", name, source)
		}
		if row := "| sounds/" + name + " | `uisfx-minimal/" + source + "` |"; !strings.Contains(string(credits), row) {
			t.Errorf("%s: no mapping row in CREDITS.md", name)
		}
	}
}
