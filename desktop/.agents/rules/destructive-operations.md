# Destructive operations

- **Never `rm -rf` user files.** Move them to the Trash (`mv` into `~/.Trash` under a unique name). The only `rm` allowed is on a folder the same code just made with `mktemp -d`.
- **Files a cleanup writes live outside every folder it trashes.** The uninstall log is `<cache>/agent-chime-uninstall.log`, beside `<cache>/agent-chime`, not in it.
- **Detection fails closed.** When the original installation's presence cannot be read (unreadable or unparseable ledger, consumers with no readable helper), treat it as present and keep what it shares. The Go side computes `originalHere` before it removes anything.
- **Refuse to run as root.** Under sudo the uninstaller would miss the user's app and rewrite agent files as root.
- **Other tools' config files:** back up before editing, change only our own key, restore byte for byte after a capture or test, and compare checksums. Another tool may own a key in the same file (for example `~/.gemini/config/hooks.json`).
- **Never touch the original's own entries**, such as its marketplace lines in `~/.codex/config.toml`.
