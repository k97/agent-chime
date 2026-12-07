# Coding guardrails

- **Think before coding.** State assumptions and what the change must reach (callers, tests, fixtures, the uninstall script, the release workflow). Ask when the request is ambiguous.
- **Simplicity first.** The smallest change that fully solves the request. No options, layers or "for later" code nobody asked for.
- **Surgical changes.** Every changed line traces to the request. Copy or behaviour changes get their own commit or are named in the message, not hidden in a broad "fixes" commit.
- **Goal-driven execution.** Turn the request into checks you can run (see Verification in `desktop/AGENTS.md`), run them, and say what was not checked.
