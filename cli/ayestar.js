#!/usr/bin/env node
import { spawnSync } from "node:child_process";
import { fileURLToPath } from "node:url";
import { mkdir, readdir, readFile, rename, stat, writeFile } from "node:fs/promises";
import { homedir } from "node:os";
import { join } from "node:path";
import { setTimeout as sleep } from "node:timers/promises";

// Same rule as the hooks: the MCP URL without /mcp.
const server = (process.env.AYESTAR_URL || "https://www.ayestar.com/mcp").replace(/\/+$/, "").replace(/\/mcp$/, "");
const directory = process.env.AYESTAR_CONFIG_DIR || join(process.env.XDG_CONFIG_HOME || join(homedir(), ".config"), "ayestar");
const credentials = join(directory, "agent-login.json");

async function request(url, form) {
  const response = await fetch(url, {
    method: form ? "POST" : "GET", redirect: "error",
    body: form && new URLSearchParams(form),
    signal: AbortSignal.timeout(10_000),
  });
  return { ok: response.ok, body: await response.json().catch(() => ({})) };
}

// Codex does not expand plugin-relative paths in stdio arguments.
async function installAdapter() {
  const bin = join(directory, "bin");
  await mkdir(bin, { recursive: true, mode: 0o700 });
  for (const file of ["auth.py", "agent.py"]) {
    const contents = await readFile(new URL("./" + file, import.meta.url));
    const path = join(bin, file);
    const temp = path + "." + process.pid;
    await writeFile(temp, contents, { mode: 0o600, flag: "wx" });
    await rename(temp, path);
  }
}

async function login() {
  const cli = await request(server + "/.well-known/ayestar-cli");
  if (!cli.ok) throw new Error(server + " does not support logging in from the command line.");
  const { issuer, client_id } = cli.body;
  const { body: workos } = await request(issuer + "/.well-known/oauth-authorization-server");
  if (!workos.device_authorization_endpoint) throw new Error(issuer + " does not support device login.");

  const start = await request(workos.device_authorization_endpoint, { client_id, scope: "openid email offline_access" });
  if (!start.ok) throw new Error("Could not start the login: " + (start.body.error || "unknown error"));
  const { device_code, user_code, verification_uri, verification_uri_complete, expires_in } = start.body;
  console.log("To log in, open: " + (verification_uri_complete || verification_uri));
  console.log("Check that the page shows: " + user_code);

  let interval = start.body.interval || 5;
  const deadline = Date.now() + expires_in * 1000;
  while (Date.now() < deadline) {
    await sleep(interval * 1000);
    const { ok, body } = await request(workos.token_endpoint, {
      grant_type: "urn:ietf:params:oauth:grant-type:device_code", device_code, client_id,
    });
    if (ok) {
      // The ID token identifies the local login. The API verifies the access token.
      const { email, sub } = JSON.parse(Buffer.from(body.id_token.split(".")[1], "base64url"));
      if (!sub || !body.access_token || !body.refresh_token || !Number.isFinite(body.expires_in)) {
        throw new Error("WorkOS did not return a renewable login.");
      }
      const check = await fetch(server + "/cli/networks", {
        headers: { Authorization: "Bearer " + body.access_token },
        redirect: "error", signal: AbortSignal.timeout(10000),
      });
      if (!check.ok || !Array.isArray(await check.json())) throw new Error("Ayestar did not accept this login. Check the server configuration.");
      await installAdapter();
      credentialsCommand("login", {
        server, client_id,
        token_endpoint: workos.token_endpoint,
        revocation_endpoint: workos.revocation_endpoint,
        access_token: body.access_token,
        refresh_token: body.refresh_token,
        expires_at: Math.floor(Date.now() / 1000) + body.expires_in,
        email, subject: sub,
      });
      console.log("Logged in as " + email + ". " + (process.env.AYESTAR_CAPTURE
        ? "AYESTAR_CAPTURE overrides the default in this shell."
        : "Capture is off. To enable it, run npx ayestar capture on"));
      return;
    }
    if (body.error === "slow_down") interval += 5;
    else if (body.error === "expired_token") break;
    else if (body.error !== "authorization_pending") {
      throw new Error(body.error === "access_denied" ? "The login was declined." : "The login failed: " + (body.error || "unknown error"));
    }
  }
  throw new Error("The code expired. Run npx ayestar login again.");
}

// Use the same lock and rotating token as concurrent plugin hooks. No secrets
// in argv or environment variables.
function credentialsCommand(action, value) {
  const result = spawnSync("python3", ["-B", fileURLToPath(new URL("./auth.py", import.meta.url)), action, server], {
    encoding: "utf8", input: JSON.stringify(value ?? null),
  });
  if (result.error) throw new Error("Ayestar requires Python 3.9+ on macOS or Linux.");
  if (result.status !== 0) throw new Error(result.stderr.trim() || "Could not update credentials.");
  return JSON.parse(result.stdout);
}

async function capture(setting) {
  if (!["on", "off"].includes(setting)) throw new Error("Usage: npx ayestar capture on|off");
  credentialsCommand(setting);
  console.log("Capture " + setting + (process.env.AYESTAR_CAPTURE ? " (AYESTAR_CAPTURE overrides this in the current shell)" : ""));
}

async function network(action = "list", name, argument, confirm, ...extra) {
  const usage = "Usage: npx ayestar network list | create NAME | rename NAME NEW_NAME | default NAME | delete NAME --confirm NAME";
  const sizes = { list: 1, create: 2, rename: 3, default: 2, delete: 4 };
  if (extra.length || Math.max(1, process.argv.length - 3) !== sizes[action]) throw new Error(usage);
  if (action === "delete" && (argument !== "--confirm" || confirm !== name)) throw new Error(usage);
  if (action === "default" && name.startsWith("-")) throw new Error(usage);

  const token = credentialsCommand("token");
  async function api(change) {
    const response = await fetch(server + "/cli/networks", {
      method: change ? "POST" : "GET", redirect: "error",
      headers: { Authorization: "Bearer " + token, "Content-Type": "application/json" },
      body: change && JSON.stringify(change), signal: AbortSignal.timeout(10000),
    });
    if (!response.ok) throw new Error((await response.text()).trim() || "Network request failed.");
    if (!change) return response.json();
  }

  if (action === "create") {
    await api({ action, name });
  } else if (action !== "list") {
    const found = (await api()).find(item => item.name === name);
    if (!found) throw new Error("Unknown network. Run npx ayestar network list");
    if (action === "default" && found.shared) {
      console.log("Shared network. Members can read its memories and saved transcripts.");
    }
    await api({ action, id: found.id, name: action === "rename" ? argument : undefined, confirm });
  }

  printNetworks(await api());
}

function printNetworks(items) {
  const rows = [["NETWORK", "ROLE", "EPISODES", "WIKIS", "STATUS"]];
  for (const item of items) {
    const status = [item.default && "default", item.shared && "shared", item.name === process.env.AYESTAR_NETWORK && "shell"];
    rows.push([item.name, item.role, String(item.episodes), String(item.wikis), status.filter(Boolean).join(", ")]);
  }
  const widths = rows[0].map((_, i) => Math.max(...rows.map(row => row[i].length)));
  for (const [name, role, episodes, wikis, status] of rows) {
    console.log([name.padEnd(widths[0]), role.padEnd(widths[1]), episodes.padStart(widths[2]),
      wikis.padStart(widths[3]), status].join("  ").trimEnd());
  }
}

async function logout() {
  const login = credentialsCommand("logout");
  let revoked = true;
  if (login?.refresh_token && login.revocation_endpoint) {
    revoked = await request(login.revocation_endpoint, {
      client_id: login.client_id, token: login.refresh_token, token_type_hint: "refresh_token",
    }).then(response => response.ok, () => false);
  }
  console.log("Logged out. Conversations are no longer saved to Ayestar.");
  if (!revoked) console.error("WorkOS could not be reached to revoke the login. It was removed from this computer.");
}

// Read-only. Status does not need to rotate tokens.
async function status() {
  const login = await readFile(credentials, "utf8").then(JSON.parse, () => null);
  const mine = login?.server === server ? login : null; // Same rule as the hooks.
  const reachable = await request(server + "/.well-known/ayestar-cli").then(response => response.ok, () => false);

  // Same rule as the hooks: AYESTAR_CAPTURE wins, otherwise use explicit consent.
  const override = (process.env.AYESTAR_CAPTURE || "").trim().toLowerCase();
  const note = override ? " (AYESTAR_CAPTURE=" + override + " in this shell)" : "";
  const off = override && !["full", "conversation", "1", "true", "yes", "on"].includes(override);
  let account = "not logged in";
  let capture = "off. Run: npx ayestar login";
  if (mine?.refresh_token) {
    account = "logged in" + (mine.email ? " as " + mine.email : "");
    capture = (override ? off : !mine.capture) ? "off" + note : "on" + (override === "full" ? ", including tool output" : "") + note;
  } else if (mine) {
    // The hooks keep only the server after WorkOS rejects the refresh token.
    account = "login expired";
    capture = "paused. Run: npx ayestar login";
  } else if (off) {
    capture = "off" + note;
  }

  // The hooks write a cursor file per transcript only after the server accepts an upload.
  const claude = process.env.CLAUDE_CONFIG_DIR || join(homedir(), ".claude");
  const plugins = join(claude, "plugins", "data");
  const pluginDirs = await readdir(plugins).then(names => names.map(name => join(plugins, name, "ayestar-capture")), () => []);
  const claudeSaved = Math.max(...await Promise.all([...pluginDirs, join(claude, "ayestar-capture")].map(newest)));
  const codexSaved = await newest(join(process.env.CODEX_HOME || join(homedir(), ".codex"), "ayestar-capture"));

  const row = (label, value) => console.log(label.padEnd(12) + value);
  row("Server", server + (reachable ? " (reachable)" : " (unreachable)"));
  row("Login", account);
  row("Network", process.env.AYESTAR_NETWORK !== undefined
    ? (process.env.AYESTAR_NETWORK || "(empty, invalid)") + " (shell)"
    : "default");
  row("Capture", capture);
  row("Last saved", "Claude Code  " + ago(claudeSaved));
  row("", "Codex        " + ago(codexSaved));
  process.exitCode = capture.startsWith("on") ? 0 : 1;
}

// The newest cursor file's modification time in milliseconds, or 0.
async function newest(dir) {
  const names = await readdir(dir).catch(() => []);
  const times = await Promise.all(names.filter(name => name.endsWith(".json")).map(name => stat(join(dir, name)).then(info => info.mtimeMs, () => 0)));
  return Math.max(0, ...times);
}

function ago(time) {
  if (!time) return "never";
  const seconds = (Date.now() - time) / 1000;
  for (const [unit, size] of [["day", 86400], ["hour", 3600], ["minute", 60]]) {
    const count = Math.floor(seconds / size);
    if (count >= 1) return count + " " + unit + (count > 1 ? "s" : "") + " ago";
  }
  return "just now";
}

const commands = { login, logout, status, capture, network, setup: installAdapter };
const command = commands[process.argv[2]];
if (!Object.hasOwn(commands, process.argv[2])) {
  console.error("Usage: npx ayestar login | logout | status | capture | network | setup");
  process.exit(2);
}
command(...process.argv.slice(3)).catch(error => {
  console.error(error.message);
  process.exit(1);
});
