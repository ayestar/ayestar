import { createServer } from "node:http";
import { readFileSync } from "node:fs";
import { renderPage } from "./render.js";

const host = process.env.PORTAL_HOST || "0.0.0.0";
const port = Number(process.env.PORTAL_PORT || 8082);
const system2 = process.env.SYSTEM2_MCP_URL || "http://127.0.0.1:8081/mcp";

const assets = new Map([
  ["/assets/portal.css", ["text/css; charset=utf-8", readFileSync(new URL("./assets/portal.css", import.meta.url))]],
  ["/assets/portal.js", ["text/javascript; charset=utf-8", readFileSync(new URL("./assets/portal.js", import.meta.url))]],
]);

async function getWikis() {
  const response = await fetch(system2, {
    method: "POST",
    headers: { "Content-Type": "application/json", Accept: "application/json, text/event-stream" },
    body: JSON.stringify({
      jsonrpc: "2.0",
      id: 1,
      method: "tools/call",
      params: { name: "get_wiki", arguments: {} },
    }),
    signal: AbortSignal.timeout(5000),
  });
  if (!response.ok) throw new Error("System2 returned " + response.status);
  const { result } = await response.json();
  const wikis = result?.structuredContent?.wikis;
  if (result?.isError || !Array.isArray(wikis)) throw new Error("System2 returned an invalid wiki list");
  return wikis.sort((left, right) => left.title.localeCompare(right.title) || left.id.localeCompare(right.id));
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
    "Content-Security-Policy": "default-src 'none'; style-src 'self'; script-src 'self'; img-src 'self' data:; base-uri 'none'; frame-ancestors 'none'",
  };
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
