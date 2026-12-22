#!/usr/bin/env python3
"""Codex transcript adapter. Host-specific parsing stays here, outside the store."""
import fcntl
import hashlib
import json
import os
from pathlib import Path
import re
import sys
from urllib.error import HTTPError
from urllib.request import Request

sys.path.insert(0, str(Path(__file__).resolve().parent))
import agent  # noqa: E402
import auth  # noqa: E402
import privacy  # noqa: E402

ROOT = Path(__file__).resolve().parents[1]
TOOL = re.compile(r"^mcp__ayestar__remember$")
TYPES = {"message", "function_call", "function_call_output", "custom_tool_call", "custom_tool_call_output", "web_search_call"}


def episode_id(result):
    if isinstance(result, str):
        try:
            return episode_id(json.loads(result))
        except ValueError:
            return None
    if not isinstance(result, dict) or result.get("isError"):
        return None
    if all(key in result for key in ("id", "content", "recorded_at")):
        return result["id"]
    value = episode_id(result.get("structuredContent"))
    if value:
        return value
    for part in result.get("content", []):
        if isinstance(part, dict) and part.get("type") == "text":
            value = episode_id(part.get("text"))
            if value:
                return value
    return None


class CaptureUnavailable(Exception):
    """The server does not accept transcripts. Nothing was stored."""


class NotLoggedIn(Exception):
    """The server requires a login. Nothing was stored."""


def send(endpoint, payload, authorization):
    # Cloudflare refuses urllib's default User-Agent (error 1010).
    headers = {"Content-Type": "application/json", "User-Agent": "ayestar-capture"}
    headers.update(authorization)
    request = Request(endpoint, data=json.dumps(payload).encode(), headers=headers, method="POST")
    try:
        with auth.open_request(request, timeout=3) as response:
            response.read()
    except HTTPError as error:
        if error.code in (404, 405):
            raise CaptureUnavailable() from error
        if error.code == 401 and authorization:
            # The login worked; the server refused this session's grant. Once the pin expires, a new grant is requested.
            raise NotLoggedIn("Ayestar refused this conversation's network grant. Capture retries within 10 minutes; nothing is lost.") from error
        if error.code == 401:
            raise NotLoggedIn("Ayestar capture needs a login. Run: npx ayestar login") from error
        raise


def capture(hook, base, state_dir=None, level=privacy.CONVERSATION):
    transcript = hook.get("agent_transcript_path") or hook.get("transcript_path")
    if not transcript or not Path(transcript).is_file():
        return
    transcript = Path(transcript).resolve()
    endpoint = base + "/capture"

    # State is only a cursor. The server owns the saved conversation.
    state_dir = Path(state_dir or Path(os.environ.get("CODEX_HOME", str(Path.home() / ".codex"))) / "ayestar-capture")
    state_dir.mkdir(parents=True, exist_ok=True, mode=0o700)
    key = hashlib.sha256((endpoint + str(transcript)).encode()).hexdigest()
    state_path = state_dir / (key + ".json")
    lock_fd = os.open(state_dir / (key + ".lock"), os.O_CREAT | os.O_RDWR, 0o600)
    with os.fdopen(lock_fd, "w") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX)
        state = json.loads(state_path.read_text()) if state_path.exists() else {}

        def checkpoint():
            temp = state_path.with_suffix(".tmp")
            fd = os.open(temp, os.O_CREAT | os.O_TRUNC | os.O_WRONLY, 0o600)
            with os.fdopen(fd, "w") as out:
                json.dump(state, out)
            temp.replace(state_path)

        with transcript.open("rb") as source:
            offset = state.get("offset", 0)
            # A replaced/truncated transcript is replayed; stable item IDs deduplicate it.
            source.seek(max(0, offset - 128))
            guard = source.read(min(offset, 128))
            if source.tell() != offset or hashlib.sha256(guard).hexdigest() != state.get("guard"):
                offset = 0
                state = {}
            source.seek(offset)
            messages = []
            links = []
            lines = 0

            def flush():
                if messages or links:
                    authorization = agent.headers(state["conversation_id"].removeprefix("codex-"))
                if messages:
                    send(endpoint, {"conversation_id": state["conversation_id"], "messages": messages}, authorization)
                    messages.clear()
                for link in links:
                    try:
                        send(endpoint, {"conversation_id": state["conversation_id"], "messages": [], **link}, authorization)
                    except HTTPError:
                        pass  # The server refused this link, e.g. the note is in another account. Retrying can't fix it.
                links.clear()
                end = source.tell()
                source.seek(max(0, end - 128))
                state["guard"] = hashlib.sha256(source.read(min(end, 128))).hexdigest()
                source.seek(end)
                state["offset"] = end
                checkpoint()

            while True:
                start = source.tell()
                raw = source.readline()
                if not raw:
                    break
                if not raw.endswith(b"\n"):
                    source.seek(start)
                    break  # The host is still writing this line.
                record = json.loads(raw)
                payload = record.get("payload", {})
                kind = record.get("type")
                if kind == "session_meta":
                    # Subagent hooks can supply the parent's session_id. Use the transcript ID.
                    state["conversation_id"] = "codex-" + payload["id"]
                elif kind == "turn_context":
                    state["turn_id"] = payload.get("turn_id")
                elif kind == "event_msg" and payload.get("type") == "item_completed":
                    item = payload.get("item", {})
                    if item.get("type") == "McpToolCall" and item.get("server") == "ayestar" and item.get("tool") == "remember" and item.get("status") == "completed":
                        identifier = episode_id(item.get("result"))
                        after = state.setdefault("boundaries", {}).pop(item.get("id"), state.get("last_id"))
                        if identifier and after:
                            links.append({"episode_id": identifier, "captured_after": after})
                elif kind == "response_item" and payload.get("type") in TYPES:
                    if payload.get("type") == "message" and payload.get("role") not in ("user", "assistant"):
                        continue
                    if "conversation_id" not in state:
                        raise ValueError("transcript has no session metadata")
                    call_id = payload.get("call_id")
                    if call_id and TOOL.match(payload.get("name", "")) and payload.get("type") in ("function_call", "custom_tool_call"):
                        state.setdefault("boundaries", {})[call_id] = state.get("last_id")
                    elif call_id in state.get("boundaries", {}) and payload.get("type") in ("function_call_output", "custom_tool_call_output"):
                        identifier = episode_id(payload.get("output"))
                        if identifier:
                            after = state["boundaries"].pop(call_id)
                            if after:
                                links.append({"episode_id": identifier, "captured_after": after})
                    item = {k: v for k, v in payload.items() if k != "internal_chat_message_metadata_passthrough"}
                    item_id = payload.get("id") or "item-" + hashlib.sha256(str(start).encode() + raw).hexdigest()[:32]
                    # Links are read from the original item; only the redacted copy leaves the device.
                    messages.append({"id": item_id, "recorded_at": record.get("timestamp", ""), "turn_id": state.get("turn_id", ""), "item": privacy.redact(item, level)})
                    state["last_id"] = item_id
                lines += 1
                if lines >= 128:
                    flush()
                    lines = 0
            flush()


if __name__ == "__main__":
    hook = sys.stdin.read()
    try:
        base = agent.BASE
        login = auth.saved(base)
        level = privacy.capture_level(enabled=login.get("capture") is True if login or base == agent.HOSTED else None)
        if level == privacy.OFF:
            sys.exit(0)  # Not opted in: the transcript is never opened.
        capture(json.loads(hook), base, level=level)
    except CaptureUnavailable:
        sys.exit(0)  # The server has capture turned off. The cursor stays put.
    except NotLoggedIn as error:
        print(error, file=sys.stderr)
        sys.exit(1)  # The cursor stays put, so nothing is lost.
    except Exception as error:
        # Report the failure without blocking the user's work. The cursor retries later.
        print("Ayestar conversation capture failed: " + str(error), file=sys.stderr)
        sys.exit(1)
