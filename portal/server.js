// i dont do frontend code
import { createServer } from "node:http";
import { randomBytes } from "node:crypto";
import { readFileSync } from "node:fs";
import { WorkOS } from "@workos-inc/node";
import { scopePage, renderActivity, renderEpisodes, renderPage, wikiSearchHit } from "./render.js";
import { episodeQuery } from "./episodes.js";

const host = process.env.PORTAL_HOST || "0.0.0.0";
const port = Number(process.env.PORTAL_PORT || 8082);
const system2 = process.env.SYSTEM2_MCP_URL || "http://127.0.0.1:8081/mcp";

// With WorkOS configured, every page requires sign-in and a network membership.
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

// Only the authenticated portal session supplies the subject.
async function accountRequest(user, route, id, body) {
  const url = new URL("accounts/" + route, system2.replace(/\/$/, ""));
  url.searchParams.set("subject", user.id);
  if (id) url.searchParams.set("id", id);
  return fetch(url, {
    method: body === undefined ? "GET" : "POST", body,
    headers: { Authorization: "Bearer " + login.secret, "Content-Type": "application/json" },
    signal: AbortSignal.timeout(5000), redirect: "error",
  });
}

async function manageMembers(user, id, body) {
  if (!id) return new Response("Missing network.", { status: 400 });
  let change;
  if (body !== undefined) {
    try { change = JSON.parse(body); } catch { return new Response("Invalid change.", { status: 400 }); }
    if (change?.action === "leave" || change?.action === "remove") {
      return accountRequest(user, "members", id, JSON.stringify({ action: change.action, member: change.member }));
    }
    if (change?.action !== "add" || typeof change.email !== "string" || !change.email.trim()) {
      return new Response("Enter an email address.", { status: 400 });
    }
  }

  // Check ownership before querying the directory. Never accept a WorkOS ID from the browser.
  const result = await accountRequest(user, "members", id);
  if (!result.ok) return result;
  const members = await result.json();
  const directory = login.workos.userManagement;
  if (change) {
    const email = change.email.trim().toLowerCase();
    const { data } = await directory.listUsers({ email });
    const target = data.find(person => person.emailVerified && person.email.toLowerCase() === email);
    if (!target) return new Response("No verified Ayestar account found.", { status: 404 });
    return accountRequest(user, "members", id, JSON.stringify({ action: "add", target: target.id }));
  }
  return Response.json(await Promise.all(members.filter(m => m.role === "member").map(async member => {
    const person = await directory.getUser(member.subject).catch(() => null);
    return { id: member.id, email: person?.email ?? "Member #" + member.id };
  })));
}

async function manageNetworks(request, response, user, pathname, id) {
  let body;
  if (request.method === "POST") {
    body = "";
    request.setEncoding("utf8");
    for await (const part of request) {
      body += part;
      if (body.length > 4096) return response.writeHead(413).end();
    }
  }
  const result = pathname === "/members"
    ? await manageMembers(user, id, body)
    : await accountRequest(user, "networks", "", body);
  response.writeHead(result.status, {
    "Content-Type": result.ok ? "application/json" : "text/plain; charset=utf-8",
    "Cache-Control": "no-store", "X-Content-Type-Options": "nosniff",
  }).end(await result.text());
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

class ToolError extends Error {}

async function callSystem2(name, args, token, signal) {
  const timeout = AbortSignal.timeout(name === "save_wiki" ? 60000 : name === "search_wikis" ? 20000 : 5000);
  const response = await fetch(system2, {
    method: "POST",
    headers: { "Content-Type": "application/json", Accept: "application/json, text/event-stream", ...(token && { Authorization: "Bearer " + token }) },
    body: JSON.stringify({
      jsonrpc: "2.0",
      id: 1,
      method: "tools/call",
      params: { name, arguments: args },
    }),
    signal: signal ? AbortSignal.any([signal, timeout]) : timeout,
  });
  if (!response.ok) throw new Error("System2 returned " + response.status);
  const { result } = await response.json();
  if (result?.isError) throw new ToolError(result.content?.[0]?.text || "Tool failed");
  if (!result?.structuredContent) throw new Error("System2 could not run " + name);
  return result.structuredContent;
}

async function getWikis(token, ids = []) {
  const { wikis } = await callSystem2("get_wiki", ids.length ? { ids } : {}, token);
  if (!Array.isArray(wikis)) throw new Error("System2 returned an invalid wiki list");
  return wikis.sort((left, right) => left.title.localeCompare(right.title) || left.id.localeCompare(right.id));
}

async function searchWikis(query, token, signal) {
  // Keep the whole question for semantic ranking and exact phrases. Avoid
  // pulling unrelated pages into the results on common question words.
  const words = query.match(/[\p{L}\p{N}_]+/gu) || [];
  const terms = words.filter(word => !/^(a|an|the|to|in|on|of|for|at|is|are|was|were|do|did|how|what|when|where|why|who|which|i|my|we|our|you|and|or|with|about|can|could|would|should|that|it)$/i.test(word));
  const keywords = [...new Set([query, ...terms])];
  let result;
  let fallback = false;
  try {
    result = await callSystem2("search_wikis", { query, keywords }, token, signal);
  } catch (error) {
    if (signal.aborted || !words.length) throw error;
    result = await callSystem2("search_wikis", { keywords }, token, signal);
    fallback = true;
  }
  return { matches: result.matches.map(match => wikiSearchHit(match, query)), fallback };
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

async function portalRequest(path, token, options = {}) {
  return fetch(new URL(path, system2.replace(/\/$/, "")), {
    ...options,
    headers: { ...options.headers, ...(token && { Authorization: "Bearer " + token }) },
    signal: AbortSignal.timeout(25000),
  });
}

async function updateWiki(request, response, id, token) {
  const reply = (status, error) => response.writeHead(status, {
    "Content-Type": "application/json", "Cache-Control": "no-store",
  }).end(JSON.stringify({ error }));
  let draft;
  try {
    const chunks = [];
    let size = 0;
    for await (const chunk of request) {
      size += chunk.length;
      if (size > 2 * 1024 * 1024) return reply(413, "The edit is too large to save (2 MB maximum).");
      chunks.push(chunk);
    }
    draft = JSON.parse(Buffer.concat(chunks).toString("utf8"));
  } catch {
    return reply(400, "Couldn’t read the request. Try again.");
  }
  if (typeof draft?.version !== "string" || !/^sha256:[a-f0-9]{64}$/.test(draft.version)) {
    return reply(400, "Reload the page and try again.");
  }
  if (request.method === "DELETE") {
    try {
      const result = await portalRequest("wikis/" + id, token, {
        method: "DELETE", headers: { "If-Match": JSON.stringify(draft.version) },
      });
      if (result.status === 412) return reply(409, "This wiki changed or was deleted. Reload before trying again.");
      if (result.status !== 204) throw new Error("Deletion failed");
      return reply(200);
    } catch {
      return reply(503, "Couldn’t confirm deletion. Reload to check the wiki.");
    }
  }
  if (typeof draft.title !== "string" || !draft.title.trim() || /[\r\n]/.test(draft.title) ||
      typeof draft.body !== "string" || !draft.body.trim()) {
    return reply(400, "A single-line title and page content are required.");
  }
  try {
    const content = "# " + draft.title.trim() + "\n\n" + draft.body.replace(/^\n+/, "");
    const result = await callSystem2("save_wiki", { id, content, expected_fingerprint: draft.version }, token);
    if (result.wiki?.id !== id) throw new Error("Unexpected save response");
    return reply(200);
  } catch (error) {
    if (error instanceof ToolError) {
      if (error.message.includes("wiki fingerprint conflict")) {
        return reply(409, "This page changed while you were editing. Copy your draft, then reload to review the latest version.");
      }
      if (/^(wiki |a wiki |section labels |invalid wiki link |duplicate footnote |missing footnote |## References |all footnote |episode references not found|.*ambiguous episode reference)/i.test(error.message)) {
        return reply(422, error.message.split(/; |\. No wiki/)[0]);
      }
    }
    return reply(503, "Couldn’t confirm the save. Keep your draft and try again.");
  }
}

const server = createServer(async (request, response) => {
  const url = new URL(request.url, "http://localhost");
  const scope = login && /^\/n\/([A-Za-z0-9_.-]+)(?=\/)/.exec(url.pathname);
  const pathname = scope ? url.pathname.slice(scope[0].length) : url.pathname;
  const searchParams = url.searchParams;
  const managing = login && (pathname === "/networks" || pathname === "/members");
  const changing = managing && request.method === "POST";
  const route = /^\/wikis\/([A-Za-z0-9][A-Za-z0-9_-]{0,159})$/.exec(pathname);
  const editing = route && ["PUT", "DELETE"].includes(request.method);
  if (editing || changing) {
    const origin = login ? login.url : "http://" + request.headers.host;
    if (request.headers.origin !== origin || request.headers["content-type"]?.split(";")[0] !== "application/json") {
      response.writeHead(403).end();
      return;
    }
  } else if (request.method !== "GET" && request.method !== "HEAD") {
    response.writeHead(405, { Allow: route ? "GET, HEAD, PUT, DELETE" : "GET, HEAD" }).end();
    return;
  }
  const asset = assets.get(pathname);
  if (asset) {
    response.writeHead(200, { "Content-Type": asset[0] }).end(asset[1]);
    return;
  }
  let token, network, networkName;
  if (login) {
    if (await handleLogin(request, response, pathname, searchParams)) return;
    const visitor = await signedIn(request).catch(error => {
      console.error("Session check failed:", error.message);
      return null;
    });
    if (!visitor) {
      if (editing || changing) {
        response.writeHead(401).end();
        return;
      }
      response.writeHead(302, { Location: "/login", "Set-Cookie": cookie(sessionCookie, "", 0) }).end();
      return;
    }
    if (visitor.setCookie) response.setHeader("Set-Cookie", visitor.setCookie);
    try {
      if (managing) return await manageNetworks(request, response, visitor.user, pathname, searchParams.get("id"));
      const result = await accountRequest(visitor.user, "token", scope?.[1]);
      if (result.status === 404) return response.writeHead(404).end("Network unavailable.");
      if (!result.ok) throw new Error("Could not resolve network");
      ({ token, network, name: networkName } = await result.json());
      if (!token || !networkName || !/^[A-Za-z0-9][A-Za-z0-9_.-]*$/.test(network) || (scope && network !== scope[1])) {
        throw new Error("Invalid network response");
      }
    } catch (error) {
      console.error("Account request failed:", error.message);
      response.writeHead(503, { "Content-Type": "text/plain; charset=utf-8" }).end("Could not load your account.");
      return;
    }
  }
  if (editing) return updateWiki(request, response, route[1], token);
  const headers = {
    "Content-Type": "text/html; charset=utf-8",
    "Cache-Control": "no-store",
    "Referrer-Policy": "same-origin",
    "Content-Security-Policy": "default-src 'none'; style-src 'self'; script-src 'self'; connect-src 'self'; img-src 'self' data:; font-src 'self'; base-uri 'none'; frame-ancestors 'none'",
  };
  const page = (status, html) => response.writeHead(status, headers).end(scopePage(html, network, networkName));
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

  if (pathname === "/wiki-search") {
    const json = { ...headers, "Content-Type": "application/json; charset=utf-8" };
    const query = (searchParams.get("q") || "").trim();
    if (!query || query.length > 500) return response.writeHead(400, json).end("{}");
    const controller = new AbortController();
    response.on("close", () => controller.abort());
    try {
      const result = await searchWikis(query, token, controller.signal);
      response.writeHead(200, json).end(JSON.stringify(result));
    } catch {
      if (!controller.signal.aborted) response.writeHead(503, json).end("{}");
    }
    return;
  }

  if (pathname === "/episodes") {
    try {
      const args = episodeQuery(searchParams);
      let result;
      if (args.query) {
        const found = await portalRequest("episode-search", token, {
          method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(args),
        });
        if (found.status === 400) {
          const reason = await found.text();
          if (reason.includes("ambiguous episode reference")) throw new RangeError("That prefix matches multiple episodes. Use a longer ID.");
          throw new RangeError("Check your search and filters, then try again.");
        }
        if (!found.ok) throw new Error("Search unavailable");
        result = await found.json();
      } else {
        result = await callSystem2("read_episodes", args, token);
      }
      if (!Array.isArray(result.episodes)) throw new Error("Invalid episode list");
      page(200, renderEpisodes(searchParams, result));
    } catch (error) {
      const problem = error instanceof RangeError ? error.message :
        error instanceof ToolError && error.message.includes("ambiguous episode reference")
          ? "That prefix matches multiple episodes. Use a longer ID." : "";
      page(problem ? 400 : 503, renderEpisodes(searchParams, null,
        problem || "Episodes couldn’t load. Try the search again."));
    }
    return;
  }

  if (pathname === "/activity") {
    try {
      const result = await portalRequest("dreamer-events", token);
      if (!result.ok) throw new Error("System2 returned " + result.status);
      const events = await result.json();
      if (!Array.isArray(events)) throw new Error("Invalid activity response");
      page(200, renderActivity(events));
    } catch (error) {
      console.error("Activity request failed:", error.message);
      page(503, renderActivity([], "Activity couldn’t load. Try reloading the page."));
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
    page(missing ? 404 : 200, html);
  } catch (error) {
    console.error("Portal request failed:", error.message);
    page(503, renderPage([], undefined, false, "Try reloading the page. If it keeps happening, we’re probably already on it."));
  }
});

server.listen(port, host, () => console.log("Wiki library at http://" + host + ":" + port));
