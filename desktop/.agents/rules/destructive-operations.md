# Destructive operations

- **Never `rm -rf` user files.** Move them to the Trash (`mv` into `~/.Trash` under a unique name). The only `rm` allowed is on a folder the same code just made with `mktemp -d`.
- **Files a cleanup writes live outside every folder it trashes.** The uninstall log is `<cache>/agent-chime-uninstall.log`, beside `<cache>/agent-chime`, not in it.
- **Detection fails closed.** When the original installation's presence cannot be read (unreadable or unparseable ledger, consumers with no readable helper), treat it as present and keep what it shares. The Go side computes `originalHere` before it removes anything.
- **Refuse to run as root.** Under sudo the uninstaller would miss the user's app and rewrite agent files as root.
- **Other tools' config files:** back up before editing, change only our own key, restore byte for byte after a capture or test, and compare checksums. Another tool may own a key in the same file (for example `~/.gemini/config/hooks.json`).
- **Never touch the original's own entries**, such as its marketplace lines in `~/.codex/config.toml`.
- **Clean an old install from agents before running Uninstall.** An old engine cannot remove agents added after it (alpha.3 has no `setup-codex --remove` or `setup-antigravity`), so Uninstall leaves their hooks. Once the control root is in the Trash, no engine can remove them either: it refuses ("native directory inode changed"). Update the app first, or Remove each agent in the newer app, then Uninstall.
