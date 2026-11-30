import { createServer } from "node:http";
import { readFileSync } from "node:fs";
import { renderActivity, renderPage } from "./render.js";

const host = process.env.PORTAL_HOST || "0.0.0.0";
const port = Number(process.env.PORTAL_PORT || 8082);
const system2 = process.env.SYSTEM2_MCP_URL || "http://127.0.0.1:8081/mcp";

const assets = new Map([
  ["/assets/portal.css", ["text/css; charset=utf-8", readFileSync(new URL("./assets/portal.css", import.meta.url))]],
  ["/assets/portal.js", ["text/javascript; charset=utf-8", readFileSync(new URL("./assets/portal.js", import.meta.url))]],
]);

async function callSystem2(name, args) {
  const response = await fetch(system2, {
    method: "POST",
    headers: { "Content-Type": "application/json", Accept: "application/json, text/event-stream" },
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

async function getWikis(ids = []) {
  const { wikis } = await callSystem2("get_wiki", ids.length ? { ids } : {});
  if (!Array.isArray(wikis)) throw new Error("System2 returned an invalid wiki list");
  return wikis.sort((left, right) => left.title.localeCompare(right.title) || left.id.localeCompare(right.id));
}

async function getCitedEpisode(wikiID, episodeID) {
  const [wiki] = await getWikis([wikiID]);
  if (wiki?.id !== wikiID || !wiki.episode_ids?.includes(episodeID)) return null;

  const { episodes } = await callSystem2("read_episodes", { ids: [episodeID], limit: 1 });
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
  const { pathname } = new URL(request.url, "http://localhost");
  const asset = assets.get(pathname);
  if (asset) {
    response.writeHead(200, { "Content-Type": asset[0] }).end(asset[1]);
    return;
  }
  const route = /^\/wikis\/([A-Za-z0-9][A-Za-z0-9_-]*)$/.exec(pathname);
  const headers = {
    "Content-Type": "text/html; charset=utf-8",
    "Cache-Control": "no-store",
    "Content-Security-Policy": "default-src 'none'; style-src 'self'; script-src 'self'; connect-src 'self'; img-src 'self' data:; base-uri 'none'; frame-ancestors 'none'",
  };
  const citation = /^\/wikis\/([A-Za-z0-9][A-Za-z0-9_-]*)\/episodes\/([A-Za-z0-9_-]+)$/.exec(pathname);
  if (citation) {
    const episodeHeaders = { ...headers, "X-Content-Type-Options": "nosniff", Vary: "Accept" };
    const textHeaders = { ...episodeHeaders, "Content-Type": "text/plain; charset=utf-8" };
    try {
      const episode = await getCitedEpisode(citation[1], citation[2]);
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
      const result = await fetch(new URL("dreamer-events", system2.replace(/\/$/, "")), { signal: AbortSignal.timeout(5000) });
      if (!result.ok) throw new Error("System2 returned " + result.status);
      const events = await result.json();
      if (!Array.isArray(events)) throw new Error("Invalid activity response");
      response.writeHead(200, headers).end(renderActivity(events));
    } catch (error) {
      console.error("Activity request failed:", error.message);
      response.writeHead(503, headers).end(renderActivity([], "Could not load Dreamer activity from System2."));
    }
    return;
  }

  if (!route && pathname !== "/") {
    response.writeHead(404, { "Content-Type": "text/plain; charset=utf-8" }).end("Page unavailable");
    return;
  }
  try {
    const wikis = await getWikis();
    const selected = route ? wikis.find(wiki => wiki.id === route[1]) : wikis[0];
    const missing = Boolean(route && !selected);
    const html = renderPage(wikis, selected, missing);
    response.writeHead(missing ? 404 : 200, headers).end(html);
  } catch (error) {
    console.error("Portal request failed:", error.message);
    response.writeHead(503, headers).end(renderPage([], undefined, false, "Start System2 and reload this page."));
  }
});

server.listen(port, host, () => console.log("Wiki library at http://" + host + ":" + port));
