# Ayestar CLI

Claude Code and Codex CLI share one Ayestar login per computer. Requires Node
18+ and Python 3.9+ on macOS or Linux. Install the local plugins first.

```sh
npx ayestar login
npx ayestar network list
npx ayestar network create work
AYESTAR_NETWORK=work claude
AYESTAR_NETWORK=work codex --no-daemon
```

Open the link, verify the code and approve. Login also installs the local
Codex adapter. On upgrade, refresh both plugins, review their hooks, and run
login again. Remove duplicate manually configured Ayestar MCP servers to
avoid a second connection using a different login.

## Networks

Use the portal network menu or these commands.

```sh
npx ayestar network list
npx ayestar network create personal
npx ayestar network rename personal home
npx ayestar network default home
npx ayestar network delete work --confirm work
```

Deletion permanently removes the network and its data. Choose another default
before deleting the current default. Names are case sensitive and contain up
to 64 letters, digits, dots, hyphens or underscores, starting with an ASCII
letter or digit.

`network list` shows your role, episode and wiki counts, and which network
is the default. The CLI and portal set the same default for ChatGPT, Claude.ai,
Claude Code and Codex. Use `AYESTAR_NETWORK=work` to override it for a new
coding session. The list marks that network with `shell`. Codex needs
`--no-daemon` for this: its shared background server starts the plugin with
its own environment, not the shell's.

The plugins save the network ID and account for each conversation on this
computer. Resuming keeps that ID across renames and default changes. A conflicting selection,
deleted network or different account blocks access. Conversations started
before upgrade have no local pin. Resume those on their original network.

## Optional conversation capture

Shared networks follow the same capture settings as private ones. Members
can read existing memories and saved transcripts. To keep transcripts out of a
particular session, launch with `AYESTAR_CAPTURE=off`.

Login leaves capture off. Use `npx ayestar capture on` to enable it for both
plugins or `npx ayestar capture off` to disable it. Enabling capture can
upload earlier messages in an active conversation. Start a fresh conversation
to avoid that. Likely credentials are redacted locally. See the
[privacy notice](https://github.com/ayestar/ayestar/blob/main/privacy.md).

`AYESTAR_CAPTURE` overrides the saved setting for the process. Use `off`,
`conversation` (messages), or `full` (also tool output and attachments).
`npx ayestar status` reports the login, shell selection, capture setting and
last upload per app. It exits 0 when capture is on and 1 otherwise.

## Local files and self-hosting

Under `~/.config/ayestar/`, `$XDG_CONFIG_HOME/ayestar/` or `$AYESTAR_CONFIG_DIR`, `agent-login.json`
holds the shared credentials,
`bin/` holds the Codex adapter, and `sessions/`
holds pins and short-lived network grants. Keep this directory private.
To keep two accounts logged in at once, give each its own
`AYESTAR_CONFIG_DIR`, for example one per Claude profile.
`npx ayestar logout` removes the local login and attempts refresh-token
revocation. Already issued network grants expire within ten minutes.

Set `AYESTAR_URL` to the server's MCP URL in the same environment as the
CLI and agents. For a single-network server without authentication, run
`npx ayestar setup` to install the Codex adapter without signing in and
leave `AYESTAR_NETWORK` unset.

[Apache-2.0](LICENSE)
