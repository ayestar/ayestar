// i dont do frontend code
import { createServer } from "node:http";
import { randomBytes } from "node:crypto";
import { readFileSync } from "node:fs";
import { WorkOS } from "@workos-inc/node";
import { renderActivity, renderPage } from "./render.js";

const host = process.env.PORTAL_HOST || "0.0.0.0";
const port = Number(process.env.PORTAL_PORT || 8082);
const system2 = process.env.SYSTEM2_MCP_URL || "http://127.0.0.1:8081/mcp";

// With WorkOS configured, every page requires sign-in and shows only the user's own network.
const login = process.env.WORKOS_API_KEY && {
  workos: new WorkOS(process.env.WORKOS_API_KEY, { clientId: process.env.WORKOS_CLIENT_ID }),
  clientId: process.env.WORKOS_CLIENT_ID,
  cookiePassword: process.env.WORKOS_COOKIE_PASSWORD,
  url: (process.env.PORTAL_URL || "").replace(/\/$/, ""),
  secret: process.env.SYSTEM2_SECRET,
};
if (login && !(login.clientId && login.cookiePassword?.length >= 32 && login.url && login.secret)) {
  throw new Error("Sign-in needs WORKOS_CLIENT_ID, WORKOS_COOKIE_PASSWORD (32+ characters), PORTAL_URL and SYSTEM2_SECRET.");
}
const sessionCookie = "ayestar_session";
const stateCookie = "ayestar_login_state";

const assets = new Map([
  ["/assets/portal.css", ["text/css; charset=utf-8", readFileSync(new URL("./assets/portal.css", import.meta.url))]],
  ["/assets/portal.js", ["text/javascript; charset=utf-8", readFileSync(new URL("./assets/portal.js", import.meta.url))]],
  ["/assets/theme.js", ["text/javascript; charset=utf-8", readFileSync(new URL("./assets/theme.js", import.meta.url))]],
  ["/assets/favicon.svg", ["image/svg+xml", readFileSync(new URL("./assets/favicon.svg", import.meta.url))]],
  ...["instrument-serif", "instrument-serif-italic", "inter", "jetbrains-mono"].map(name =>
    ["/assets/fonts/" + name + ".woff2", ["font/woff2", readFileSync(new URL("./assets/fonts/" + name + ".woff2", import.meta.url))]]),
]);

function cookies(request) {
  return Object.fromEntries((request.headers.cookie || "").split(";").map(part => {
    const at = part.indexOf("=");
    return [part.slice(0, at).trim(), decodeURIComponent(part.slice(at + 1).trim())];
  }));
}

function cookie(name, value, maxAge) {
  return `${name}=${encodeURIComponent(value)}; Path=/; HttpOnly; Secure; SameSite=Lax; Max-Age=${maxAge}`;
}

// Returns the signed-in user and any refreshed session cookie, or null.
async function signedIn(request) {
  const sessionData = cookies(request)[sessionCookie];
  if (!sessionData) return null;
  const session = login.workos.userManagement.loadSealedSession({ sessionData, cookiePassword: login.cookiePassword });
  const current = await session.authenticate();
  if (current.authenticated) return { user: current.user };
  const refreshed = await session.refresh().catch(() => null);
  if (!refreshed?.authenticated || !refreshed.sealedSession) return null;
  return { user: refreshed.user, setCookie: cookie(sessionCookie, refreshed.sealedSession, 30 * 86400) };
}

// System2 issues a short-lived token for the user's own network.
async function networkToken(user) {
  const url = new URL("accounts/token", system2.replace(/\/$/, ""));
  url.searchParams.set("subject", user.id);
  const response = await fetch(url, { headers: { Authorization: "Bearer " + login.secret }, signal: AbortSignal.timeout(5000) });
  if (!response.ok) throw new Error("System2 returned " + response.status + " for the account");
  return (await response.json()).token;
}

async function handleLogin(request, response, pathname, query) {
  if (pathname === "/login") {
    const state = randomBytes(16).toString("hex");
    const location = login.workos.userManagement.getAuthorizationUrl({
      provider: "authkit", clientId: login.clientId, redirectUri: login.url + "/callback", state,
    });
    response.writeHead(302, { Location: location, "Set-Cookie": cookie(stateCookie, state, 600) }).end();
    return true;
  }
  if (pathname === "/callback") {
    const state = cookies(request)[stateCookie];
    const code = query.get("code");
    if (!code || !state || query.get("state") !== state) {
      response.writeHead(400, { "Content-Type": "text/plain; charset=utf-8" }).end("Sign-in expired. Go back and try again.");
      return true;
    }
    try {
      const { sealedSession } = await login.workos.userManagement.authenticateWithCode({
        clientId: login.clientId, code, session: { sealSession: true, cookiePassword: login.cookiePassword },
      });
      response.writeHead(302, { Location: "/", "Set-Cookie": [cookie(sessionCookie, sealedSession, 30 * 86400), cookie(stateCookie, "", 0)] }).end();
    } catch (error) {
      console.error("Sign-in failed:", error.message);
      response.writeHead(400, { "Content-Type": "text/plain; charset=utf-8" }).end("Sign-in failed. Go back and try again.");
    }
    return true;
  }
  if (pathname === "/logout") {
    let location = login.url;
    const sessionData = cookies(request)[sessionCookie];
    if (sessionData) {
      const session = login.workos.userManagement.loadSealedSession({ sessionData, cookiePassword: login.cookiePassword });
      location = await session.getLogoutUrl({ returnTo: login.url }).catch(() => login.url);
    }
    response.writeHead(302, { Location: location, "Set-Cookie": cookie(sessionCookie, "", 0) }).end();
    return true;
  }
  return false;
}

async function callSystem2(name, args, token) {
  const response = await fetch(system2, {
    method: "POST",
    headers: { "Content-Type": "application/json", Accept: "application/json, text/event-stream", ...(token && { Authorization: "Bearer " + token }) },
    body: JSON.stringify({
      jsonrpc: "2.0",
      id: 1,
      method: "tools/call",
      params: { name, arguments: args },
    }),
    signal: AbortSignal.timeout(5000),
  });
  if (!response.ok) throw new Error("System2 returned " + response.status);
  const { result } = await response.json();
  if (result?.isError || !result?.structuredContent) throw new Error("System2 could not run " + name);
  return result.structuredContent;
}

async function getWikis(token, ids = []) {
  const { wikis } = await callSystem2("get_wiki", ids.length ? { ids } : {}, token);
  if (!Array.isArray(wikis)) throw new Error("System2 returned an invalid wiki list");
  return wikis.sort((left, right) => left.title.localeCompare(right.title) || left.id.localeCompare(right.id));
}

async function getCitedEpisode(token, wikiID, episodeID) {
  const [wiki] = await getWikis(token, [wikiID]);
  if (wiki?.id !== wikiID || !wiki.episode_ids?.includes(episodeID)) return null;

  const { episodes } = await callSystem2("read_episodes", { ids: [episodeID], limit: 1 }, token);
  if (!Array.isArray(episodes)) throw new Error("System2 returned an invalid episode list");
  if (!episodes.length) return null;
  const { id, content, recorded_at, citation, conversation_id, captured_after } = episodes[0];
  if (typeof content !== "string") throw new Error("System2 returned an invalid episode");
  return { id, content, recorded_at, citation, conversation_id, captured_after };
}

const server = createServer(async (request, response) => {
  if (request.method !== "GET" && request.method !== "HEAD") {
    response.writeHead(405, { Allow: "GET, HEAD" }).end();
    return;
  }
  const { pathname, searchParams } = new URL(request.url, "http://localhost");
  const asset = assets.get(pathname);
  if (asset) {
    response.writeHead(200, { "Content-Type": asset[0] }).end(asset[1]);
    return;
  }
  let token;
  if (login) {
    if (await handleLogin(request, response, pathname, searchParams)) return;
    const visitor = await signedIn(request).catch(error => {
      console.error("Session check failed:", error.message);
      return null;
    });
    if (!visitor) {
      response.writeHead(302, { Location: "/login", "Set-Cookie": cookie(sessionCookie, "", 0) }).end();
      return;
    }
    if (visitor.setCookie) response.setHeader("Set-Cookie", visitor.setCookie);
    try {
      token = await networkToken(visitor.user);
    } catch (error) {
      console.error("Account request failed:", error.message);
      response.writeHead(503, { "Content-Type": "text/plain; charset=utf-8" }).end("Could not load your account.");
      return;
    }
  }
  const route = /^\/wikis\/([A-Za-z0-9][A-Za-z0-9_-]*)$/.exec(pathname);
  const headers = {
    "Content-Type": "text/html; charset=utf-8",
    "Cache-Control": "no-store",
    "Content-Security-Policy": "default-src 'none'; style-src 'self'; script-src 'self'; connect-src 'self'; img-src 'self' data:; font-src 'self'; base-uri 'none'; frame-ancestors 'none'",
  };
  const citation = /^\/wikis\/([A-Za-z0-9][A-Za-z0-9_-]*)\/episodes\/([A-Za-z0-9_-]+)$/.exec(pathname);
  if (citation) {
    const episodeHeaders = { ...headers, "X-Content-Type-Options": "nosniff", Vary: "Accept" };
    const textHeaders = { ...episodeHeaders, "Content-Type": "text/plain; charset=utf-8" };
    try {
      const episode = await getCitedEpisode(token, citation[1], citation[2]);
      if (!episode) {
        response.writeHead(404, textHeaders).end("Episode unavailable.");
      } else if (request.headers.accept?.includes("application/json")) {
        response.writeHead(200, { ...episodeHeaders, "Content-Type": "application/json; charset=utf-8" }).end(JSON.stringify(episode));
      } else {
        response.writeHead(200, textHeaders).end(episode.content);
      }
    } catch (error) {
      console.error("Episode request failed:", error.message);
      response.writeHead(503, textHeaders).end("Could not load the episode.");
    }
    return;
  }

  if (pathname === "/activity") {
    try {
      const result = await fetch(new URL("dreamer-events", system2.replace(/\/$/, "")), {
        headers: token ? { Authorization: "Bearer " + token } : {}, signal: AbortSignal.timeout(5000),
      });
      if (!result.ok) throw new Error("System2 returned " + result.status);
      const events = await result.json();
      if (!Array.isArray(events)) throw new Error("Invalid activity response");
      response.writeHead(200, headers).end(renderActivity(events));
    } catch (error) {
      console.error("Activity request failed:", error.message);
      response.writeHead(503, headers).end(renderActivity([], "Activity couldn’t load. Try reloading the page."));
    }
    return;
  }

  if (!route && pathname !== "/") {
    response.writeHead(404, { "Content-Type": "text/plain; charset=utf-8" }).end("Page unavailable");
    return;
  }
  try {
    const wikis = await getWikis(token);
    const selected = route ? wikis.find(wiki => wiki.id === route[1]) : wikis[0];
    const missing = Boolean(route && !selected);
    const html = renderPage(wikis, selected, missing);
    response.writeHead(missing ? 404 : 200, headers).end(html);
  } catch (error) {
    console.error("Portal request failed:", error.message);
    response.writeHead(503, headers).end(renderPage([], undefined, false, "Try reloading the page. If it keeps happening, we’re probably already on it."));
  }
});

server.listen(port, host, () => console.log("Wiki library at http://" + host + ":" + port));
