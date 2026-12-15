import assert from "node:assert/strict";
import { EventEmitter } from "node:events";
import { Server } from "node:http";
import test from "node:test";
import { renderPage, wikiSearchHit } from "./render.js";

const wiki = {
  id: "travel",
  title: "Travel",
  content: "# Travel\n\nOur itinerary.[^1]\n\n## Getting **around**\n\nTake the subway downtown.[^1]\n\n## References\n\n[^1]: episode:12345678\n",
};
const lead = { label: "(Top)", semantic_similarity: .31 };
const section = { label: "Getting around", semantic_similarity: .72 };

test("wiki results link to the rendered heading and omit citation markup", () => {
  const match = { wiki, sections: [lead, section] };
  const hit = wikiSearchHit(match, "public transportation");
  assert.equal(hit.label, section.label);
  assert.equal(hit.excerpt, "Take the subway downtown.");
  assert.ok(hit.href.startsWith("/wikis/travel#section-"));
  assert.ok(renderPage([wiki], wiki).includes(`id="${hit.href.split("#")[1]}"`));
  const titleHit = wikiSearchHit(match, "TRAVEL");
  assert.equal(titleHit.href, "/wikis/travel");
  assert.equal(titleHit.excerpt, "Our itinerary.");
});

test("wiki search sends a question and keywords, then retries without embeddings on failure", async t => {
  delete process.env.WORKOS_API_KEY;
  process.env.SYSTEM2_MCP_URL = "http://system2.test/mcp";
  let handle;
  t.mock.method(Server.prototype, "listen", function () {
    [handle] = this.listeners("request");
  });
  const calls = [];
  let offline = false;
  t.mock.method(globalThis, "fetch", async (_, options) => {
    const { params } = JSON.parse(options.body);
    calls.push(params);
    if (offline && params.arguments.query) return Response.json({ result: { isError: true } });
    const sections = offline ? [{ label: section.label, keyword_score: 1, matched_keywords: ["subway"] }] : [section];
    return Response.json({ result: { structuredContent: { matches: [{ wiki, sections }] } } });
  });
  await import("./server.js");
  async function search(query) {
    const response = new EventEmitter();
    response.writeHead = (code, headers) => Object.assign(response, { code, headers });
    response.end = content => { response.body = JSON.parse(content); };
    await handle({ method: "GET", url: "/wiki-search?q=" + encodeURIComponent(query), headers: {} }, response);
    assert.equal(response.code, 200);
    assert.equal(response.headers["Cache-Control"], "no-store");
    return response.body;
  }
  const query = "How do we get downtown?";
  const result = await search(query);
  assert.equal(result.fallback, false);
  assert.equal(calls[0].name, "search_wikis");
  assert.equal(calls[0].arguments.query, query);
  assert.ok(calls[0].arguments.keywords.includes("downtown"));
  assert.equal(result.matches[0].label, section.label);
  assert.equal(result.matches[0].content, undefined);
  offline = true;
  const fallback = await search("subway");
  assert.equal(fallback.fallback, true);
  assert.equal(fallback.matches[0].excerpt, "Take the subway downtown.");
  assert.deepEqual(calls[2].arguments, { keywords: ["subway"] });
});
