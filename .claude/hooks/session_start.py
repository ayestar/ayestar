import json
from pathlib import Path
import re
import sys

sys.path.insert(0, str(Path(__file__).resolve().parent))
import agent  # noqa: E402


root = Path(__file__).resolve().parents[1]
skill = root / "ayestar-memory/SKILL.md"
text = skill.read_text(encoding="utf-8")
body = re.sub(r"\A---\r?\n.*?\r?\n---(?:\r?\n|\Z)", "", text, count=1, flags=re.S)
output = {
    "hookSpecificOutput": {
        "hookEventName": "SessionStart",
        "additionalContext": body.strip(),
    }
}
try:
    agent.headers(json.load(sys.stdin)["session_id"])
except (OSError, ValueError, KeyError) as error:
    output["systemMessage"] = "Ayestar unavailable. " + str(error)
print(json.dumps(output))
