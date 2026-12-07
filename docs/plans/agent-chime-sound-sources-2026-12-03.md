# Agent Chime: open-source sound sources (checked 2026-12-03)

License text was read per source. Nothing was listened to, and upstream sample
provenance was not traced. Re-check each license when a file is vendored.

## Recommended starter set

| Source | License | Credit needed | Contents |
|---|---|---|---|
| [UI SFX](https://github.com/romainsimon/uisfx) | CC0 audio (`LICENSE-AUDIO`), MIT code | No | 936 files, MP3 and OGG, max 1.6 s. Vendor only `packages/uisfx/sounds`, starting with the `minimal` pack |
| [Kenney Interface Sounds](https://kenney.nl/assets/interface-sounds) ([WAV mirror](https://github.com/Calinou/kenney-interface-sounds)) | CC0 | No | 100 files, max 1.9 s |
| [akx/Notifications](https://github.com/akx/Notifications) | Take CC BY 3.0 (README only) | Yes | 36 OGG, 19 WAV, max 11.2 s |

## Also qualify

| Source | License | Caveat |
|---|---|---|
| [Kenney UI Audio](https://kenney.nl/assets/ui-audio) | CC0 | About 50 files, mostly clicks |
| [Kenney Digital Audio](https://kenney.nl/assets/digital-audio) | CC0 | 63 OGG, arcade style |
| [Robin Lamb UI Sound Effects](https://opengameart.org/content/ui-sound-effects-button-clicks-user-feedback-notifications) | CC0 | Built from sample libraries that were not checked |
| [Tox/Sounds](https://github.com/Tox/Sounds) | CC BY 4.0 | 31 FLAC. Pack READMEs use narrower wording than the license files |
| [MCAT-B chimes](https://github.com/metastable-void/MCAT-B-chimes) | CC BY 4.0 | 12 MP3. Only the 128 kbps previews are covered |
| [pimoroni/fx-sounds](https://github.com/pimoroni/fx-sounds) | CC0 audio | Sirens and loops, weak fit, needs a build |
| [SoundUI](https://github.com/ssdvr/SoundUI) | MIT | 120 AIFF. MIT text does not name audio |

## Share-alike (outside the current CC0 and CC-BY decision)

[KDE Ocean](https://github.com/KDE/ocean-sound-theme) (CC BY-SA 4.0),
[Ubuntu Yaru](https://github.com/ubuntu/yaru) and
[Pop!_OS](https://github.com/pop-os/gtk-theme) sounds (CC BY-SA 4.0),
[freedesktop theme](https://github.com/freedesktop-unofficial-mirror/sound-theme-freedesktop)
(mixed), [p0ss Interface Starter Pack](https://opengameart.org/content/interface-sounds-starter-pack)
(CC BY-SA 3.0 or GPL).

## Rejected

Pixabay, Mixkit, ZapSplat and SND forbid redistributing the raw files.
[soundcn](https://github.com/kapishdima/soundcn),
[peon-ping](https://github.com/PeonPing/peon-ping) and
[og-packs](https://github.com/PeonPing/og-packs) carry game audio.
[elementary sound-theme](https://github.com/elementary/sound-theme) has mixed provenance.

## Not verified

Google Material sounds (original page is gone; only secondhand license evidence).

## Existing bundled sounds

No license or source record was found for the five MP3s in `sounds/`. Before a public
release, replace them with files from the list above or get provenance from upstream.
