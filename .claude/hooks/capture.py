import fcntl
import hashlib
import json
import os
from pathlib import Path
import sys
from urllib.error import HTTPError
from urllib.request import Request

sys.path.insert(0, str(Path(__file__).resolve().parent))
import agent  # noqa: E402
import auth  # noqa: E402
import privacy  # noqa: E402


ROOT = Path(__file__).resolve().parents[1]
REMEMBER_TOOLS = {"mcp__ayestar__remember", "mcp__plugin_ayestar_ayestar__remember"}
BLOCK_TYPES = {
    "text", "image", "document", "tool_use", "tool_result",
    "server_tool_use", "web_search_tool_result", "web_fetch_tool_result",
}


class CaptureUnavailable(Exception):
    """The server does not accept transcripts. Nothing was stored."""


class NotLoggedIn(Exception):
    """The server requires a login. Nothing was stored."""


def send(endpoint, payload, authorization):
    # Cloudflare refuses urllib's default User-Agent (error 1010).
    headers = {"Content-Type": "application/json", "User-Agent": "ayestar-capture"}
    headers.update(authorization)
    request = Request(endpoint, json.dumps(payload).encode(), headers=headers, method="POST")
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


def episode_id(result):
    if isinstance(result, str):
        try:
            return episode_id(json.loads(result))
        except ValueError:
            return None
    if isinstance(result, list):
        for part in result:
            if identifier := episode_id(part):
                return identifier
    if isinstance(result, dict) and not result.get("isError"):
        if all(key in result for key in ("id", "content", "recorded_at")):
            return result["id"]
        for key in ("structuredContent", "content", "text"):
            if identifier := episode_id(result.get(key)):
                return identifier
    return None


def message(record):
    role = record.get("type")
    if role not in ("user", "assistant"):
        return None
    if any(record.get(key) for key in ("isMeta", "isCompactSummary", "isVisibleInTranscriptOnly")):
        return None
    content = (record.get("message") or {}).get("content")
    if isinstance(content, list):
        content = [block for block in content if isinstance(block, dict) and block.get("type") in BLOCK_TYPES]
    if content:
        return {"type": "message", "role": role, "content": content}
    return None


def link_episodes(record, content, anchor, calls):
    if not isinstance(content, list):
        return []
    links = []
    for block in content:
        if block["type"] == "tool_use" and block.get("name") in REMEMBER_TOOLS:
            calls[block["id"]] = anchor
        elif block["type"] == "tool_result":
            after = calls.pop(block.get("tool_use_id"), None)
            if after and not block.get("is_error"):
                identifier = episode_id(block.get("content"))
                if identifier is None and len(content) == 1:
                    identifier = episode_id(record.get("toolUseResult"))
                if identifier:
                    links.append({"episode_id": identifier, "captured_after": after})
    return links


def tail_digest(source, offset):
    size = min(offset, 128)
    source.seek(offset - size)
    return hashlib.sha256(source.read(size)).hexdigest()


def capture(hook, base, level=privacy.CONVERSATION):
    path = hook.get("agent_transcript_path") or hook.get("transcript_path")
    if not path or not Path(path).expanduser().is_file():
        return
    transcript = Path(path).expanduser().resolve()
    conversation_id = "claude-" + hook["session_id"]
    if transcript.parent.name == "subagents":
        conversation_id += "-" + transcript.stem

    endpoint = base + "/capture"
    authorization = agent.headers(hook["session_id"])
    config_dir = os.environ.get("CLAUDE_CONFIG_DIR") or Path.home() / ".claude"
    state_dir = Path(os.environ.get("CLAUDE_PLUGIN_DATA") or config_dir) / "ayestar-capture"
    state_dir.mkdir(parents=True, exist_ok=True, mode=0o700)
    key = hashlib.sha256((endpoint + "\0" + str(transcript)).encode()).hexdigest()
    state_path = state_dir / (key + ".json")
    fd = os.open(state_dir / (key + ".lock"), os.O_CREAT | os.O_RDWR, 0o600)
    with os.fdopen(fd) as lock:
        fcntl.flock(lock, fcntl.LOCK_EX)
        with transcript.open("rb") as source:
            state = json.loads(state_path.read_text()) if state_path.exists() else {}
            offset = state.get("offset", 0)
            if tail_digest(source, offset) != state.get("guard") or source.tell() != offset:
                state, offset = {}, 0
                source.seek(0)
            calls = state.setdefault("remember_calls", {})
            messages, links = [], []

            def flush():
                nonlocal offset
                end = source.tell()
                if end == offset:
                    return
                if messages:
                    send(endpoint, {"conversation_id": conversation_id, "messages": messages}, authorization)
                    messages.clear()
                for link in links:
                    try:
                        send(endpoint, {"conversation_id": conversation_id, "messages": [], **link}, authorization)
                    except HTTPError:
                        pass  # The server refused this link, e.g. the note is in another account. Retrying can't fix it.
                links.clear()
                state["guard"] = tail_digest(source, end)
                state["offset"] = offset = end
                temp = state_path.with_suffix(".tmp")
                out_fd = os.open(temp, os.O_CREAT | os.O_TRUNC | os.O_WRONLY, 0o600)
                with os.fdopen(out_fd, "w") as out:
                    json.dump(state, out)
                temp.replace(state_path)

            while True:
                start = source.tell()
                raw = source.readline()
                if not raw:
                    break
                if not raw.endswith(b"\n"):
                    source.seek(start)
                    break
                record = json.loads(raw)
                item = message(record)
                if item is None:
                    continue
                message_id = record.get("uuid") or "item-" + hashlib.sha256(str(start).encode() + raw).hexdigest()[:32]
                anchor = state.get("last_id", message_id)
                links.extend(link_episodes(record, item["content"], anchor, calls))
                # Links are read from the original item; only the redacted copy leaves the device.
                messages.append({"id": message_id, "recorded_at": record.get("timestamp", ""), "item": privacy.redact(item, level)})
                state["last_id"] = message_id
                if len(messages) >= 128:
                    flush()
            flush()


if __name__ == "__main__":
    hook = sys.stdin.read()
    try:
        base = agent.BASE
        login = auth.saved(base)
        level = privacy.capture_level(enabled=login.get("capture") is True if login or base == agent.HOSTED else None)
        if level == privacy.OFF:
            sys.exit(0)  # Not opted in: the transcript is never opened.
        capture(json.loads(hook), base, level)
    except CaptureUnavailable:
        sys.exit(0)  # The server has capture turned off. The cursor stays put.
    except NotLoggedIn as error:
        print(error, file=sys.stderr)
        sys.exit(1)  # The cursor stays put, so nothing is lost.
    except (OSError, ValueError, KeyError) as error:
        print("Ayestar conversation capture failed: " + str(error), file=sys.stderr)
        sys.exit(1)
