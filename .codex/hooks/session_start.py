#!/usr/bin/env python3
"""Load the shared memory skill into Codex session context."""

import json
from pathlib import Path
import re
import sys

sys.path.insert(0, str(Path(__file__).resolve().parent))
import agent  # noqa: E402

ROOT = Path(__file__).resolve().parents[1]


def memory_context():
    skill = ROOT / "skills/ayestar-memory/SKILL.md"
    text = skill.read_text(encoding="utf-8")
    # Frontmatter is for skill discovery; the hook supplies the instructions.
    body = re.sub(r"\A---\r?\n.*?\r?\n---(?:\r?\n|\Z)", "", text, count=1, flags=re.S).strip()
    if not body:
        raise ValueError("ayestar-memory skill has no instructions")
    return body


def main():
    try:
        context = memory_context()
    except (OSError, ValueError, KeyError) as error:
        print("Ayestar memory hook: " + str(error), file=sys.stderr)
        return 1
    output = {
        "hookSpecificOutput": {
            "hookEventName": "SessionStart",
            "additionalContext": context,
        }
    }
    try:
        agent.headers(json.load(sys.stdin)["session_id"])
    except (OSError, ValueError, KeyError) as error:
        output["systemMessage"] = "Ayestar unavailable. " + str(error)
    print(json.dumps(output))
    return 0


if __name__ == "__main__":
    sys.exit(main())
