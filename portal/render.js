import { readFileSync } from "node:fs";
import { createHash } from "node:crypto";
import MarkdownIt from "markdown-it";
import footnote from "markdown-it-footnote";

// Asset URLs carry a fingerprint of the file's contents (?v=…), so a changed file
// gets a new URL and no cache (browser or Cloudflare) can serve a stale copy.
const layout = readFileSync(new URL("./page.html", import.meta.url), "utf8")
  .replace(/\/assets\/([\w.-]+\.(?:css|js|svg))"/g, (_, name) => {
    const hash = createHash("sha256").update(readFileSync(new URL("./assets/" + name, import.meta.url))).digest("hex").slice(0, 10);
    return `/assets/${name}?v=${hash}"`;
  });
const markdown = new MarkdownIt({ html: false }).use(footnote);
const escape = markdown.utils.escapeHtml;
const wikiURL = id => "/wikis/" + encodeURIComponent(id);

function sectionAnchor(label) {
  return "section-" + Buffer.from(label.trim().toLowerCase()).toString("base64url");
}

markdown.inline.ruler.before("link", "wiki_link", (state, silent) => {
  if (!state.src.startsWith("[[", state.pos)) return false;
  const end = state.src.indexOf("]]", state.pos + 2);
  if (end < 0 || end + 2 > state.posMax) return false;

  const inside = state.src.slice(state.pos + 2, end);
  if (inside.includes("\n")) return false;
  const separator = inside.indexOf("|");
  const target = (separator < 0 ? inside : inside.slice(0, separator)).trim();
  const label = (separator < 0 ? "" : inside.slice(separator + 1)).trim() || target;
  const hash = target.indexOf("#");
  const id = hash < 0 ? target : target.slice(0, hash);
  const section = hash < 0 ? "" : target.slice(hash + 1).trim();
  if (id ? !/^[A-Za-z0-9][A-Za-z0-9_-]*$/.test(id) : !section) return false;
  if (!silent) {
    const href = (id ? wikiURL(id) : "") + (section ? "#" + sectionAnchor(section) : "");
    state.push("link_open", "a", 1).attrSet("href", href);
    state.push("text", "", 0).content = label;
    state.push("link_close", "a", -1);
  }
  state.pos = end + 2;
  return true;
});

markdown.core.ruler.after("footnote_tail", "episode_links", state => {
  const { tokens, env, Token } = state;
  for (let index = 0; index < tokens.length; index++) {
    const note = tokens[index];
    if (note.type !== "footnote_open" || tokens[index + 1]?.type !== "paragraph_open") continue;

    const children = tokens[index + 2]?.children;
    const first = children?.[0];
    const citation = first?.type === "text" && /^episode:([A-Za-z0-9_-]+)(?=\s|$)/.exec(first.content);
    if (!citation) continue;

    const [reference, id] = citation;
    const url = wikiURL(env.wikiID) + "/episodes/" + encodeURIComponent(id);
    env.episodeLinks.set(note.meta.label, url);

    const link = new Token("link_open", "a", 1);
    link.attrSet("href", url);
    link.attrSet("data-episode-url", url);
    link.attrSet("aria-haspopup", "dialog");
    const label = new Token("text", "", 0);
    label.content = reference;
    first.content = first.content.slice(reference.length);
    children.unshift(link, label, new Token("link_close", "a", -1));
  }
});

const renderFootnote = markdown.renderer.rules.footnote_ref;
markdown.renderer.rules.footnote_ref = (tokens, index, options, env, renderer) => {
  const url = env.episodeLinks.get(tokens[index].meta.label);
  if (!url) return renderFootnote(tokens, index, options, env, renderer);

  const anchor = renderer.rules.footnote_anchor_name(tokens, index, options, env, renderer);
  const caption = renderer.rules.footnote_caption(tokens, index, options, env, renderer);
  const { subId } = tokens[index].meta;
  const id = "fnref" + anchor + (subId > 0 ? ":" + subId : "");
  return `<sup class="footnote-ref"><a href="#fn${anchor}" id="${id}" data-episode-url="${escape(url)}" aria-haspopup="dialog">${caption}</a></sup>`;
};

markdown.renderer.rules.footnote_anchor = () => "";

function readWiki(wiki) {
  const env = { wikiID: wiki.id, episodeLinks: new Map() };
  const tokens = markdown.parse(wiki.content, env);
  const outline = [];
  for (let index = 0; index < tokens.length; index++) {
    const heading = tokens[index];
    if (heading.type !== "heading_open" || heading.tag !== "h2") continue;
    const label = tokens[index + 1].children.map(token => token.content).join("").trim();
    const anchor = sectionAnchor(label);
    heading.attrSet("id", anchor);
    outline.push({ title: label, href: "#" + anchor });
  }
  return { html: markdown.renderer.render(tokens, markdown.options, env), outline };
}

function navigation(id, label, links) {
  if (!links.length) return "";
  const items = links.map(link => '<li><a href="' + escape(link.href) + '">' + escape(link.title) + "</a></li>").join("");
  return '<nav aria-labelledby="' + id + '"><h2 id="' + id + '">' + label + "</h2><ul>" + items + "</ul></nav>";
}

function empty(title, text) {
  return '<div class="empty"><h1>' + escape(title) + "</h1><p>" + escape(text) + "</p></div>";
}

// First run: no pages yet, so show how to get the first memory in.
function firstRun() {
  return `<div class="empty">
    <h1>Your first memory will appear here.</h1>
    <p>Connect A* to the apps you use. As you work, it saves what matters and writes pages about you and your projects here.</p>
    <div class="term"><p class="term-head">get started</p><div class="term-body">
      <p><span class="accent">$ </span>[INSTALL COMMAND]</p>
      <p><span class="accent">$ </span>ayestar login</p>
    </div></div>
    <p><a href="https://www.ayestar.com/#get-started">Setup for Claude Code, Codex, Claude and ChatGPT</a></p>
  </div>`;
}

const utc = new Intl.DateTimeFormat("en", { dateStyle: "medium", timeStyle: "long", timeZone: "UTC" });
const usd = new Intl.NumberFormat("en-US", { style: "currency", currency: "USD", minimumFractionDigits: 2, maximumFractionDigits: 6 });

function timestamp(value) {
  const date = new Date(value);
  if (!value || !Number.isFinite(date.getTime())) return "Unrecorded";
  return `<time datetime="${date.toISOString()}">${escape(utc.format(date))}</time>`;
}

function pageLayout(content) {
  return layout.replace(/\{\{(\w+)\}\}/g, (_, name) => content[name] ?? "");
}

export function renderPage(wikis, selected, missing, problem) {
  const library = wikis.length ? `
    <aside class="library" aria-label="Library">
      <div class="library-head"><h2>Library</h2><span>${wikis.length} ${wikis.length === 1 ? "page" : "pages"}</span></div>
      <div class="search">
        <label for="wiki-filter" class="visually-hidden">Search pages</label>
        <input type="search" id="wiki-filter" placeholder="Search pages" autocomplete="off">
        <kbd aria-hidden="true">/</kbd>
      </div>
      <nav aria-label="Pages">
        <ul id="wiki-list">${wikis.map(wiki => `
          <li data-wiki="${escape(wiki.id)}">
            <a href="${wikiURL(wiki.id)}"${wiki.id === selected?.id ? ' aria-current="page"' : ""}>${escape(wiki.title)}</a>
          </li>`).join("")}
        </ul>
        <p id="no-results" class="no-results" role="status" hidden>No pages match.</p>
      </nav>
    </aside>` : "";

  let article;
  let context = "";
  if (selected) {
    const wiki = readWiki(selected);
    article = '<article class="wiki">' + wiki.html + "</article>";
    const backlinks = (selected.backlinks || []).map(link => ({ title: link.title, href: wikiURL(link.wiki_id) }));
    const sources = selected.episode_ids?.length ?? 0;
    context = '<aside class="context" aria-label="Page details">'
      + `<section aria-labelledby="meta-heading"><h2 id="meta-heading">Details</h2>
      <dl class="wiki-meta"><dt>Created</dt><dd>${timestamp(selected.created_at)}</dd>
      <dt>Last edited</dt><dd>${timestamp(selected.updated_at)}</dd>
      <dt>Sources</dt><dd>${sources} ${sources === 1 ? "conversation" : "conversations"}</dd></dl></section>`
      + navigation("contents-heading", "On this page", wiki.outline)
      + navigation("backlinks-heading", "Linked from", backlinks)
      + "</aside>";
  } else if (problem) {
    article = empty("Your library couldn’t load.", problem);
  } else if (missing) {
    article = empty("Page not found.", "It may have been merged or renamed. Choose another page from the library.");
  } else {
    article = firstRun();
  }

  return pageLayout({
    title: selected ? escape(selected.title) + " · A*" : "A*",
    libraryCurrent: ' aria-current="page"',
    layoutClass: library ? "" : " single",
    library, article, context,
  });
}

const reportMarkdown = new MarkdownIt({ html: false });
const eventNames = {
  episode_reconciliation: "Filing new memories", wiki_maintenance: "Updating your wiki",
  episode_count: "New memories added up", episode_age: "Memories were waiting", wiki_interval: "Scheduled check",
  started: "Running", completed: "Done", failed: "Failed", canceled: "Canceled", triggered: "Queued",
};
const statusClass = { started: "running", triggered: "running", failed: "failed" };

function renderEvent(event) {
  const duration = (Date.parse(event.at) - Date.parse(event.started_at)) / 1000;
  const finished = event.status !== "started" && event.status !== "triggered";
  const cost = finished ? (typeof event.cost_usd === "number" ? usd.format(event.cost_usd) : "cost unreported") : "";
  const line = [
    timestamp(event.at),
    Number.isFinite(duration) && duration >= 0 ? `<span>${Math.round(duration)} s</span>` : "",
    cost ? `<span>${escape(cost)}</span>` : "",
  ].filter(Boolean).join("");
  const fields = [
    ["Why it ran", eventNames[event.reason] ?? event.reason],
    ["Memories waiting", event.pending_episodes],
    ["Harness", event.harness],
    ["Model", event.model],
    ["Run ID", event.run_id],
    ["Session", event.session_id],
  ];
  const details = fields.filter(([, v]) => v != null && v !== "").map(([k, v]) =>
    `<dt>${k}</dt><dd>${escape(String(v))}</dd>`).join("");
  return `<li>
    <div class="event-heading"><h2>${escape(eventNames[event.dreamer] ?? event.dreamer)}</h2>
      <span class="status ${statusClass[event.status] ?? ""}">${escape(eventNames[event.status] ?? event.status)}</span></div>
    <p class="event-line">${line}</p>
    ${details ? `<details><summary>Details</summary><dl class="event-meta">${details}</dl></details>` : ""}
    ${event.report ? `<details><summary>What it did</summary><div class="report">${reportMarkdown.render(event.report)}</div></details>` : ""}
  </li>`;
}

export function renderActivity(events, problem) {
  const body = problem ? '<p class="problem">' + escape(problem) + "</p>" : events.length
    ? '<ol class="events">' + events.map(renderEvent).join("") + "</ol>"
    : '<p class="problem">Nothing yet. Runs will show up here as A* files new memories and updates your wiki.</p>';
  return pageLayout({
    title: "Activity · A*",
    activityCurrent: ' aria-current="page"',
    layoutClass: " single",
    article: '<section class="activity"><h1>Activity</h1><p class="lede">What A* has been doing in the background: filing new memories and keeping your wiki up to date.</p>' + body + "</section>",
  });
}
