"""Local MCP transport and conversation routing, identical in both plugins.

Ayestar serves stateless JSON responses. Forward one JSON-RPC message at a
time so every tool call can use the same conversation pin as capture.
"""
import hashlib
import json
import os
import re
import sys
import time
from pathlib import Path
from urllib.error import HTTPError
from urllib.request import Request

import auth

HOSTED = "https://www.ayestar.com"
BASE = (os.environ.get("AYESTAR_URL") or HOSTED).rstrip("/").removesuffix("/mcp")
NAME = os.environ.get("AYESTAR_NETWORK", "")
CLAUDE = (Path(__file__).resolve().parents[1] / ".claude-plugin").is_dir()
PROVIDER = "claude-" if CLAUDE else "codex-"


def request(path, body, headers):
    req = Request(BASE + path, body, {
        "Content-Type": "application/json", "Accept": "application/json, text/event-stream",
        "User-Agent": "ayestar-agent", **headers,
    })
    with auth.open_request(req, timeout=5 if path == "/cli/grant" else 60) as response:
        return response.read()


def state_path(kind, key):
    digest = hashlib.sha256((BASE + "\0" + PROVIDER + key).encode()).hexdigest()
    return auth.DIRECTORY / kind / (digest + ".json")


def headers(session, discovery=False):
    if not session:
        raise ValueError("Missing Ayestar session ID")
    if "AYESTAR_NETWORK" in os.environ and not re.fullmatch(r"[a-zA-Z0-9][a-zA-Z0-9_.-]{0,63}", NAME):
        raise ValueError("Invalid AYESTAR_NETWORK")
    if BASE != HOSTED and not auth.saved(BASE):
        if NAME:
            raise ValueError("Network selection requires a login")
        return {}  # Single-network self-hosted server.

    # Never key this file by login, network name or transcript path. A resumed
    # session must find its original destination even after any of those change.
    path = state_path("sessions", session)
    with auth.locked():
        login = auth.current(BASE)
        pin = auth.read(path)
        # Two accounts can have access to the same network. A conversation
        # must still belong to its original login.
        if pin and pin.get("subject") != login.get("subject"):
            raise ValueError("This conversation started under another Ayestar account. Start a new conversation or log back in to that account.")
        selector = {}
        if pin:
            selector["X-Ayestar-Network-ID"] = pin["network"]
        if not discovery and NAME and NAME != pin.get("selector"):
            selector["X-Ayestar-Network"] = NAME
        revision = hashlib.sha256(login["access_token"].encode()).hexdigest()
        if (pin.get("revision") != revision or pin.get("expires_at", 0) < time.time() + 30
                or "X-Ayestar-Network" in selector):
            try:
                data = request("/cli/grant", b"", {
                    "Authorization": "Bearer " + login["access_token"], **selector,
                })
            except HTTPError as error:
                if error.code == 404:
                    raise ValueError("Network unavailable or different from this conversation. Check npx ayestar network list.") from error
                raise
            grant = json.loads(data)
            if "X-Ayestar-Network-ID" in selector and grant["network"] != selector["X-Ayestar-Network-ID"]:
                raise ValueError("Network changed for this conversation")
            pin = dict(grant, revision=revision, subject=login.get("subject"), selector=NAME or pin.get("selector", ""))
            auth.write(path, pin)
        return {"Authorization": "Bearer " + pin["token"], "X-Ayestar-Network-ID": pin["network"]}


def tool_session(params):
    meta = params.get("_meta", {})
    if not CLAUDE:
        return meta.get("threadId")
    # Claude supplies the session to PreToolUse and only a tool-use ID to MCP.
    key = meta.get("claudecode/toolUseId")
    if not key:
        raise ValueError("Missing Claude tool-use ID")
    path = state_path("calls", key)
    session = auth.read(path).get("session")
    path.unlink(missing_ok=True)
    return session


def serve():
    # Discovery contains no user data. A fresh pin avoids carrying the previous
    # launch's default into a new conversation.
    import uuid
    discovery = str(uuid.uuid4())
    try:
        for line in sys.stdin.buffer:
            msg = json.loads(line)
            try:
                if msg.get("method") == "tools/call":
                    session = tool_session(msg["params"])
                else:
                    session = discovery
                body = request("/mcp", line, headers(session, session == discovery))
                if body:
                    print(json.dumps(json.loads(body)), flush=True)
            except (OSError, ValueError, KeyError) as error:
                if "id" in msg:
                    print(json.dumps({"jsonrpc": "2.0", "id": msg["id"],
                                      "error": {"code": -32000, "message": str(error)}}), flush=True)
    finally:
        state_path("sessions", discovery).unlink(missing_ok=True)


if __name__ == "__main__":
    if sys.argv[1:] == ["pre-tool"]:
        hook = json.load(sys.stdin)
        auth.write(state_path("calls", hook["tool_use_id"]), {"session": hook["session_id"]})
    else:
        serve()
