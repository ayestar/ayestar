#!/usr/bin/env node
// `npx ayestar login` signs this computer in to Ayestar with a WorkOS device
// code. Being logged in turns on conversation capture in the Claude Code and
// Codex plugins; `npx ayestar logout` turns it off. The plugins' hooks read the
// credentials file and refresh the token. They never start a login.
import { mkdir, readFile, rename, rm, writeFile } from "node:fs/promises";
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
      await save({
        server, client_id,
        token_endpoint: workos.token_endpoint,
        revocation_endpoint: workos.revocation_endpoint,
        access_token: body.access_token,
        refresh_token: body.refresh_token,
        expires_at: Math.floor(Date.now() / 1000) + body.expires_in,
      });
      // Only shown, never trusted, so the ID token isn't verified. It came straight from WorkOS.
      const { email } = JSON.parse(Buffer.from(body.id_token.split(".")[1], "base64url"));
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

const commands = { login, logout };
const command = commands[process.argv[2]];
if (!command) {
  console.error("Usage: npx ayestar login | logout");
  process.exit(2);
}
command().catch(error => {
  console.error(error.message);
  process.exit(1);
});
