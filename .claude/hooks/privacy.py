"""Capture consent and on-device redaction, shared by the Claude Code and Codex hooks.

The two plugin directories ship separately, so each carries an identical copy of
this file. Keep them identical; a test compares them.

Nothing here talks to the network. The hooks call `capture_level()` before they
open a transcript, and `redact()` on every item before it is uploaded.
"""
import json
import os
import re

OFF, CONVERSATION, FULL = "off", "conversation", "full"
TRUE = {"1", "true", "yes", "on"}

# Blocks that carry tool output or attachments rather than dialogue, across hosts.
# Claude Code: tool_result, web_*_tool_result, image, document.
# Codex: function_call_output, custom_tool_call_output, input_image, input_file.
OUTPUT_TYPES = {
    "tool_result", "web_fetch_tool_result", "web_search_tool_result",
    "function_call_output", "custom_tool_call_output",
}
ATTACHMENT_TYPES = {"image", "document", "input_image", "input_file"}
CALL_TYPES = {"tool_use", "server_tool_use", "function_call", "custom_tool_call"}
KEEP = ("type", "id", "call_id", "tool_use_id", "is_error", "name")
CALL_TEXT_LIMIT = 2000

SECRETS = [
    ("private_key", re.compile(r"-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----.*?(?:-----END [A-Z0-9 ]*PRIVATE KEY-----|\Z)", re.S)),
    ("api_key", re.compile(r"\bsk-[A-Za-z0-9_-]{20,}")),
    ("api_key", re.compile(r"\b[rs]k_(?:live|test)_[A-Za-z0-9]{16,}")),
    ("github_token", re.compile(r"\b(?:gh[pousr]_[A-Za-z0-9]{30,}|github_pat_[A-Za-z0-9_]{40,})")),
    ("aws_key", re.compile(r"\b(?:AKIA|ASIA)[0-9A-Z]{16}\b")),
    ("google_key", re.compile(r"\bAIza[0-9A-Za-z_-]{35}")),
    ("slack_token", re.compile(r"\bxox[abprs]-[A-Za-z0-9-]{10,}")),
    ("jwt", re.compile(r"\beyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}")),
    ("bearer", re.compile(r"(?i)(\bbearer\s+)[A-Za-z0-9._~+/=-]{16,}")),
    ("url_credentials", re.compile(r"(://)[^/\s:@]+:[^/\s@]+(?=@)")),
    # NAME=value and "name": "value". Keeps the name, drops the value. Prose such
    # as "the token limit" is left alone because it needs a : or = to match.
    ("secret", re.compile(
        r"(?i)(\b[A-Za-z0-9_.-]*(?:secret|token|passw(?:or)?d|api[_-]?key|access[_-]?key|private[_-]?key|credential)s?[A-Za-z0-9_.-]*"
        r"[\"']?\s*[:=]\s*[\"']?)(?!\[REDACTED)([^\s\"',;]{8,})")),
    # --password value, --api-key=value
    ("secret", re.compile(r"(?i)(--[a-z0-9-]*(?:secret|token|password|api-?key)[a-z0-9-]*[\s=]+)(?!\[REDACTED)([^\s\"']{8,})")),
]


def _truthy(value):
    return (value or "").strip().lower() in TRUE


def capture_level(env=None, logged_in=False):
    """Return off, conversation, or full. Anything unrecognized is off.

    AYESTAR_CAPTURE wins, so a shell profile, CI job, or a project's .envrc can
    turn capture on or off. Otherwise capture is on when `npx ayestar login`
    has signed in to this server, or when Claude Code's plugin setting is on.
    """
    env = os.environ if env is None else env
    value = (env.get("AYESTAR_CAPTURE") or "").strip().lower()
    if value:
        if value == FULL:
            return FULL
        if value == CONVERSATION or value in TRUE:
            return CONVERSATION
        return OFF
    if logged_in or _truthy(env.get("CLAUDE_PLUGIN_OPTION_CAPTURE")):
        return FULL if _truthy(env.get("CLAUDE_PLUGIN_OPTION_CAPTURE_TOOL_OUTPUT")) else CONVERSATION
    return OFF


def scrub(text):
    """Replace likely credentials in text with [REDACTED:kind]."""
    for kind, pattern in SECRETS:
        mark = "[REDACTED:" + kind + "]"
        if pattern.groups:
            text = pattern.sub(lambda m, mark=mark: m.group(1) + mark, text)
        else:
            text = pattern.sub(mark, text)
    return text


def _size(value):
    return len(value) if isinstance(value, str) else len(json.dumps(value, ensure_ascii=False, default=str))


def _clip(value):
    if isinstance(value, str) and len(value) > CALL_TEXT_LIMIT:
        return value[:CALL_TEXT_LIMIT] + "[... " + str(len(value) - CALL_TEXT_LIMIT) + " characters omitted]"
    if isinstance(value, dict):
        return {key: _clip(item) for key, item in value.items()}
    if isinstance(value, list):
        return [_clip(item) for item in value]
    return value


def redact(value, level=CONVERSATION):
    """Prepare one transcript item for upload.

    Every level scrubs likely secrets. The conversation level also replaces tool
    output and attachments with a short placeholder and clips long tool inputs,
    such as whole files passed to an edit tool.
    """
    if isinstance(value, str):
        return scrub(value)
    if isinstance(value, list):
        return [redact(item, level) for item in value]
    if not isinstance(value, dict):
        return value
    kind = value.get("type")
    if level != FULL and (kind in OUTPUT_TYPES or kind in ATTACHMENT_TYPES):
        kept = {key: value[key] for key in KEEP if key in value}
        kept["omitted"] = "attachment" if kind in ATTACHMENT_TYPES else str(_size(value)) + " characters of tool output"
        return kept
    if level != FULL and kind in CALL_TYPES:
        value = _clip(value)
    return {key: redact(item, level) for key, item in value.items()}
