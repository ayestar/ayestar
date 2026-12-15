import assert from "node:assert/strict";
import { Server } from "node:http";
import test from "node:test";

test("Activity loads events without extra request options", async t => {
  delete process.env.WORKOS_API_KEY;
  process.env.SYSTEM2_MCP_URL = "http://system2.test/mcp";
  let handle;
  t.mock.method(Server.prototype, "listen", function () {
    [handle] = this.listeners("request");
  });
  const fetch = t.mock.method(globalThis, "fetch", async (url, options) => {
    assert.equal(url.href, "http://system2.test/dreamer-events");
    assert.equal(options.method ?? "GET", "GET");
    return Response.json([{ dreamer: "wiki_maintenance", status: "completed", at: "2026-12-15T12:00:00Z" }]);
  });
  await import("./server.js");
  const response = {
    writeHead(status) { this.status = status; return this; },
    end(body) { this.body = body; },
  };
  await handle({ method: "GET", url: "/activity", headers: {} }, response);
  assert.equal(response.status, 200);
  assert.equal(fetch.mock.callCount(), 1);
  assert.match(response.body, /Updating your wiki/);
});
