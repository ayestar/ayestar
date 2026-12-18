#!/usr/bin/env node
// `npx ayestar login` signs this computer in to Ayestar with a WorkOS device
// code. Being logged in turns on conversation capture in the Claude Code and
// Codex plugins; `npx ayestar logout` turns it off; `npx ayestar status` shows
// which. The plugins' hooks read the credentials file and refresh the token.
// They never start a login.
import { mkdir, readdir, readFile, rename, rm, stat, writeFile } from "node:fs/promises";
import { homedir } from "node:os";
import { join } from "node:path";
import { setTimeout as sleep } from "node:timers/promises";

// Same rule as the hooks: the MCP URL without /mcp.
const server = (process.env.AYESTAR_URL || "https://www.ayestar.com/mcp").replace(/\/+$/, "").replace(/\/mcp$/, "");
const directory = join(process.env.XDG_CONFIG_HOME || join(homedir(), ".config"), "ayestar");
const credentials = join(directory, "credentials.json");

async function request(url, form) {
  const response = await fetch(url, {
    method: form ? "POST" : "GET",
    body: form && new URLSearchParams(form),
    signal: AbortSignal.timeout(10_000),
  });
  return { ok: response.ok, body: await response.json().catch(() => ({})) };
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
      // Only shown, never trusted, so the ID token isn't verified. It came straight from WorkOS.
      const { email } = JSON.parse(Buffer.from(body.id_token.split(".")[1], "base64url"));
      await save({
        server, client_id,
        token_endpoint: workos.token_endpoint,
        revocation_endpoint: workos.revocation_endpoint,
        access_token: body.access_token,
        refresh_token: body.refresh_token,
        expires_at: Math.floor(Date.now() / 1000) + body.expires_in,
        email,
      });
      console.log("Logged in as " + email + ". Claude Code and Codex now save your conversations to Ayestar.");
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

async function save(login) {
  await mkdir(directory, { recursive: true, mode: 0o700 });
  const temp = credentials + "." + process.pid;
  await writeFile(temp, JSON.stringify(login), { mode: 0o600 });
  await rename(temp, credentials);
}

async function logout() {
  const login = await readFile(credentials, "utf8").then(JSON.parse, () => null);
  let revoked = true;
  if (login?.refresh_token && login.revocation_endpoint) {
    revoked = await request(login.revocation_endpoint, {
      client_id: login.client_id, token: login.refresh_token, token_type_hint: "refresh_token",
    }).then(response => response.ok, () => false);
  }
  await rm(credentials, { force: true });
  console.log("Logged out. Conversations are no longer saved to Ayestar.");
  if (!revoked) console.error("WorkOS could not be reached to revoke the login. It was removed from this computer.");
}

// Read only. It never refreshes the token: WorkOS rotates the refresh token on
// every exchange, and the hooks do that under a lock this process doesn't share.
async function status() {
  const login = await readFile(credentials, "utf8").then(JSON.parse, () => null);
  const mine = login?.server === server ? login : null; // Same rule as the hooks.
  const reachable = await request(server + "/.well-known/ayestar-cli").then(response => response.ok, () => false);

  // Same rule as the hooks: AYESTAR_CAPTURE wins, otherwise the login decides.
  const override = (process.env.AYESTAR_CAPTURE || "").trim().toLowerCase();
  const note = override ? " (AYESTAR_CAPTURE=" + override + " in this shell)" : "";
  const off = override && !["full", "conversation", "1", "true", "yes", "on"].includes(override);
  let account = "not logged in";
  let capture = "off. Run: npx ayestar login";
  if (mine?.refresh_token) {
    account = "logged in" + (mine.email ? " as " + mine.email : "");
    capture = off ? "off" + note : "on" + (override === "full" ? ", including tool output" : "") + note;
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

const commands = { login, logout, status };
const command = commands[process.argv[2]];
if (!command) {
  console.error("Usage: npx ayestar login | logout | status");
  process.exit(2);
}
command().catch(error => {
  console.error(error.message);
  process.exit(1);
});
