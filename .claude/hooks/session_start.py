import json
from pathlib import Path
import re
import sys

sys.path.insert(0, str(Path(__file__).resolve().parent))
import auth  # noqa: E402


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
if auth.expired(auth.server(root)):
    output["systemMessage"] = "Ayestar capture is paused because your login expired. Run: npx ayestar login"
print(json.dumps(output))
