"""Ayestar login, shared by the Claude Code and Codex hooks.

The two plugin directories ship separately, so each carries an identical copy of
this file. Keep them identical.

`npx ayestar login` writes the credentials file. The hooks only read it and
refresh the access token. They never start a login.
"""
import fcntl
import json
import os
import re
import time
from pathlib import Path
from urllib.error import HTTPError
from urllib.parse import urlencode
from urllib.request import Request, urlopen

CREDENTIALS = Path(os.environ.get("XDG_CONFIG_HOME") or Path.home() / ".config") / "ayestar" / "credentials.json"


def server(plugin_root):
    """The Ayestar server in the plugin's .mcp.json: its MCP URL without /mcp."""
    url = json.loads((plugin_root / ".mcp.json").read_text())["mcpServers"]["ayestar"]["url"]
    url = re.sub(r"\$\{(\w+)(?::-([^}]*))?\}", lambda m: os.environ.get(m[1]) or m[2] or "", url)
    return url.rstrip("/").removesuffix("/mcp")


def saved(base):
    """The saved login for base, or None. Logging in to another server replaces it."""
    try:
        login = json.loads(CREDENTIALS.read_text())
    except (OSError, ValueError):
        return None
    return login if login.get("server") == base else None


def logged_in(base):
    return bool((saved(base) or {}).get("refresh_token"))


def expired(base):
    """True when a login was saved for base but WorkOS has since rejected it."""
    login = saved(base)
    return login is not None and not login.get("refresh_token")


def _write(login):
    temp = CREDENTIALS.with_suffix(".tmp")
    fd = os.open(temp, os.O_CREAT | os.O_TRUNC | os.O_WRONLY, 0o600)
    with os.fdopen(fd, "w") as out:
        json.dump(login, out)
    temp.replace(CREDENTIALS)


def access_token(base):
    """A current access token for base, or None when not logged in.

    WorkOS rotates the refresh token on every exchange, and hooks run at the
    same time, so the exchange happens under a lock.
    """
    if not logged_in(base):
        return None
    fd = os.open(CREDENTIALS.with_suffix(".lock"), os.O_CREAT | os.O_RDWR, 0o600)
    with os.fdopen(fd) as lock:
        fcntl.flock(lock, fcntl.LOCK_EX)
        login = saved(base)  # Another hook may have refreshed it while we waited.
        if not login or not login.get("refresh_token"):
            return None
        if login.get("expires_at", 0) > time.time() + 60:
            return login["access_token"]
        body = urlencode({
            "grant_type": "refresh_token",
            "refresh_token": login["refresh_token"],
            "client_id": login["client_id"],
        }).encode()
        try:
            with urlopen(Request(login["token_endpoint"], body), timeout=5) as response:
                token = json.load(response)
        except HTTPError as error:
            if error.code == 400 and json.load(error).get("error") == "invalid_grant":
                # Revoked or expired. Keep the server so the session hook can say so.
                _write({"server": base})
            raise
        login.update(
            access_token=token["access_token"],
            refresh_token=token.get("refresh_token", login["refresh_token"]),
            expires_at=int(time.time()) + int(token["expires_in"]),
        )
        _write(login)
        return login["access_token"]
