#!/usr/bin/env python3
"""Load the shared memory skill into Codex session context."""

import json
from pathlib import Path
import re
import sys


def memory_context():
    skill = Path(__file__).resolve().parents[1] / "skills/ayestar-memory/SKILL.md"
    text = skill.read_text(encoding="utf-8")
    # Frontmatter is for skill discovery; the hook supplies the instructions.
    body = re.sub(r"\A---\r?\n.*?\r?\n---(?:\r?\n|\Z)", "", text, count=1, flags=re.S).strip()
    if not body:
        raise ValueError("ayestar-memory skill has no instructions")
    return body


def main():
    try:
        context = memory_context()
    except (OSError, ValueError) as error:
        print("Ayestar memory hook: " + str(error), file=sys.stderr)
        return 1
    print(json.dumps({
        "hookSpecificOutput": {
            "hookEventName": "SessionStart",
            "additionalContext": context,
        }
    }))
    return 0


if __name__ == "__main__":
    sys.exit(main())
