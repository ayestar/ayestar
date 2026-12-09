"""Build a directory plugin ZIP for one deployment's public MCP endpoint."""
import argparse
import json
from pathlib import Path
from urllib.parse import urlsplit
from zipfile import ZIP_DEFLATED, ZipFile

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("url", help="Public HTTPS URL ending in /mcp")
parser.add_argument("output", type=Path, help="New ZIP path")
args = parser.parse_args()
url = urlsplit(args.url)
if (url.scheme != "https" or not url.hostname or url.path != "/mcp"
        or url.username is not None or url.password is not None or url.query or url.fragment):
    parser.error("supply the public HTTPS /mcp endpoint")

root = Path(__file__).resolve().parent
manifest = {
    "$schema": "https://agent-plugins.org/schemas/1.0.0/plugin.schema.json",
    "name": "ayestar", "version": "0.5.0",
    "description": "Remember and recall notes from your Ayestar networks.",
}
mcp = {
    "$schema": "https://agent-plugins.org/schemas/1.0.0/mcp.schema.json",
    "mcpServers": {"ayestar": {
        "url": args.url, "type": "streamable-http",
        "extensions": {"com.openai": {"auth": {
            "type": "oauth", "client": {"mode": "cimd"},
            "defaultScopes": ["openid", "offline_access"],
        }}},
    }},
}
with ZipFile(args.output, "x", compression=ZIP_DEFLATED) as archive:
    archive.writestr("plugin.json", json.dumps(manifest, indent=2))
    archive.writestr("mcp.json", json.dumps(mcp, indent=2))
    skill = "skills/ayestar-memory/SKILL.md"
    archive.write(root / skill, skill)
