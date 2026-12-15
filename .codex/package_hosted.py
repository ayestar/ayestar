"""Build an OpenAI plugin directory ZIP for one deployment's public MCP endpoint.

The package is MCP plus the skill only: the directory rejects lifecycle hooks.
OAuth endpoints are read from the server's live discovery metadata.
"""
import argparse
import json
from pathlib import Path
from urllib.parse import urlsplit
from urllib.request import Request, urlopen
from zipfile import ZIP_DEFLATED, ZipFile

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("url", help="Public HTTPS URL ending in /mcp")
parser.add_argument("output", type=Path, help="New ZIP path")
parser.add_argument("--demo-url", help="Public link to the review demo recording")
args = parser.parse_args()
url = urlsplit(args.url)
if (url.scheme != "https" or not url.hostname or url.path != "/mcp"
        or url.username is not None or url.password is not None or url.query or url.fragment):
    parser.error("supply the public HTTPS /mcp endpoint")


def fetch(address):
    # Cloudflare rejects urllib's default user agent.
    with urlopen(Request(address, headers={"User-Agent": "ayestar-package"}), timeout=10) as response:
        return json.load(response)


resource = fetch(f"https://{url.netloc}/.well-known/oauth-protected-resource/mcp")
issuer = resource["authorization_servers"][0]
server = fetch(f"{issuer}/.well-known/oauth-authorization-server")
if not server.get("client_id_metadata_document_supported"):
    raise SystemExit(f"{issuer} does not support client ID metadata documents")

root = Path(__file__).resolve().parent
version = json.loads((root / ".codex-plugin" / "plugin.json").read_text())["version"]
site = "https://www.ayestar.com"

review = {
    "test_cases": {
        "positive": [
            {"description": "Save a preference",
             "prompt": "Remember that I prefer window seats on flights.",
             "tools_triggered": "remember",
             "expected_behavior": "Saves a short note about the window seat preference and confirms it was saved."},
            {"description": "Recall a saved preference",
             "prompt": "What kind of seat do I like on flights?",
             "tools_triggered": "recall",
             "expected_behavior": "Finds the saved preference and answers that the user prefers window seats."},
            {"description": "Save a decision",
             "prompt": "I decided to use Postgres for my new project. Remember that.",
             "tools_triggered": "remember",
             "expected_behavior": "Saves a short note recording the Postgres decision and confirms it was saved."},
            {"description": "Read a whole wiki page",
             "prompt": "Show me everything you know about my travel preferences.",
             "tools_triggered": "recall, get_wiki",
             "expected_behavior": "Finds the matching wiki page and reads it in full before summarizing it."},
            {"description": "Check where a memory came from",
             "prompt": "Where did you learn that I prefer window seats?",
             "tools_triggered": "recall, get_episode",
             "expected_behavior": "Opens the original note behind the memory and shows its content and when it was recorded."},
        ],
        "negative": [
            {"description": "General knowledge needs no memory",
             "prompt": "What is the capital of France?"},
            {"description": "Creative writing needs no memory",
             "prompt": "Write a haiku about autumn."},
            {"description": "Unit conversion needs no memory",
             "prompt": "Convert 5 miles to kilometers."},
        ],
    },
    "commerce": False,
    "commerce_description": "Ayestar does not sell products or process payments in the conversation.",
}
if args.demo_url:
    review["demo_recording_url"] = args.demo_url

manifest = {
    "$schema": "https://agent-plugins.org/schemas/1.0.0/plugin.schema.json",
    "name": "ayestar",
    "version": version,
    "description": "Memory that carries across conversations and apps.",
    "author": {"name": "Ayestar", "email": "david@ayestar.com", "url": site},
    "homepage": site,
    "repository": "https://github.com/ayestar/ayestar",
    "license": "Apache-2.0",
    "keywords": ["memory", "notes", "wiki"],
    "extensions": {"com.openai": {
        "interface": {
            "displayName": "Ayestar",
            "shortDescription": "Memory across your AI apps",
            "longDescription": (
                "Ayestar gives your assistant a memory that carries across conversations and apps. "
                "When something worth keeping comes up, such as a preference, a plan, a decision, or how "
                "something turned out, it saves a short note. When earlier context could change an answer, "
                "it recalls it first.\n\n"
                "Over time, Ayestar organizes saved notes into wiki pages about the people, projects and topics "
                "in your life. Every statement on a wiki cites the note it came from.\n\n"
                "The same memory works in every app you connect it to. "
                "Ayestar is open source."
            ),
            "developerName": "Ayestar",
            "category": "Productivity",
            "capabilities": ["Save memories", "Recall memories", "Read memory wikis", "Check memory sources"],
            "websiteURL": site,
            "supportURL": "https://github.com/ayestar/ayestar/issues",
            "privacyPolicyURL": f"{site}/privacy/",
            "termsOfServiceURL": f"{site}/terms/",
            "defaultPrompt": [
                "Remember that I prefer window seats on flights.",
                "What do you remember about my current project?",
                "Where did you learn that? Show me the source.",
            ],
            "brandColor": "#e8590c",
            "brandColorDark": "#e8590c",
            "logo": "./assets/icon.png",
            "composerIcon": "./assets/icon.png",
        },
        "review": review,
        "publication": {"release_notes": "Initial release."},
    }},
}
mcp = {
    "$schema": "https://agent-plugins.org/schemas/1.0.0/mcp.schema.json",
    "mcpServers": {"ayestar": {
        "type": "streamable-http",
        "url": args.url,
        "extensions": {"com.openai": {"auth": {
            "type": "oauth",
            "authorizationUrl": server["authorization_endpoint"],
            "tokenUrl": server["token_endpoint"],
            "client": {"mode": "cimd"},
            "defaultScopes": ["openid", "offline_access"],
            "resource": args.url,
        }}},
    }},
}
with ZipFile(args.output, "x", compression=ZIP_DEFLATED) as archive:
    archive.writestr("plugin.json", json.dumps(manifest, indent=2))
    archive.writestr("mcp.json", json.dumps(mcp, indent=2))
    skill = "skills/ayestar-memory/SKILL.md"
    archive.write(root / skill, skill)
    archive.write(root / "assets" / "icon.png", "assets/icon.png")
