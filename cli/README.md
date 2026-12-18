# Ayestar CLI

The command line for [Ayestar](https://www.ayestar.com), a memory shared across Claude Code, Codex, claude.ai, ChatGPT, and anything else that speaks MCP.

It logs this computer in so the Claude Code and Codex plugins can save your conversation transcripts. Memories can then cite the conversation they came from.

Requires Node 18 or newer. Nothing to install: `npx` runs it.


## Commands

### `npx ayestar login`

Prints a link and a code. Open the link, check that the page shows the same code, and approve.
Once you're logged in, Claude Code and Codex save your conversations to Ayestar.

### `npx ayestar status`

Shows whether capture is on and when it last worked.

```
Server      https://www.ayestar.com (reachable)
Login       logged in as you@example.com
Capture     on
Last saved  Claude Code  4 minutes ago
            Codex        3 days ago
```

- `Login` is `not logged in`, `login expired`, or `logged in`. Logins made before version 0.1.2 don't show the email until you log in again.
- `Capture` is `on`, `off`, or `paused`. Paused means the login expired; run `npx ayestar login` again.
- `Last saved` is the last time the server accepted part of a transcript from that app. `never` means nothing has been saved from this computer yet.

Exits 0 when capture is on and 1 otherwise, so scripts can check it.

### `npx ayestar logout`

Revokes the login and removes it from this computer. Capture stops.


## Turning capture off without logging out

Set `AYESTAR_CAPTURE` in the shell you start Claude Code or Codex from. It overrides the login.

- `off`: nothing is saved.
- `on` or `conversation`: messages are saved. Tool output and attachments are left out, and long tool inputs are cut short.
- `full`: tool output and attachments are saved too.

`npx ayestar status` shows the value set in the shell you run it from.


## Privacy

Capture is off until you log in. Likely secrets, such as API keys and tokens, are removed on your computer before anything is sent.
Details are in [privacy.md](https://github.com/ayestar/ayestar/blob/main/privacy.md).


## Files

The login is saved to `~/.config/ayestar/credentials.json` (or `$XDG_CONFIG_HOME/ayestar/`), readable only by you.

Set `AYESTAR_URL` to use a self-hosted server instead of ayestar.com.


## License

[Apache-2.0](LICENSE). Source at [github.com/ayestar/ayestar](https://github.com/ayestar/ayestar).
