import json
from pathlib import Path
import re


skill = Path(__file__).resolve().parents[1] / "ayestar-memory/SKILL.md"
text = skill.read_text(encoding="utf-8")
body = re.sub(r"\A---\r?\n.*?\r?\n---(?:\r?\n|\Z)", "", text, count=1, flags=re.S)
print(json.dumps({
    "hookSpecificOutput": {
        "hookEventName": "SessionStart",
        "additionalContext": body.strip(),
    }
}))
