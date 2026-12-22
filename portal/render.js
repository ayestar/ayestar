import { readFileSync } from "node:fs";
import { createHash } from "node:crypto";
import MarkdownIt from "markdown-it";
import footnote from "markdown-it-footnote";
import { pageSize } from "./episodes.js";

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

function inlineText(token) {
  return token.children.map(child => child.type.endsWith("break") ? " " : child.content).join("").trim();
}

// System2 ranks pages and returns the matching sections in document order.
// Use the best section for the sidebar link, keeping the full page on the server.
export function wikiSearchHit({ wiki, sections }, query) {
  const score = section => {
    const meaning = section.semantic_similarity || 0;
    const words = section.keyword_score || 0;
    return meaning + words / (words + 4);
  };
  const exact = [wiki.title, wiki.id].some(value => value.toLowerCase() === query.toLowerCase());
  const best = exact ? sections.find(section => section.label === "(Top)") || sections[0]
    : sections.reduce((a, b) => score(a) >= score(b) ? a : b);
  const label = best.label === "(Top)" ? "" : best.label;
  const tokens = markdown.parse(wiki.content, { wikiID: wiki.id, episodeLinks: new Map() });
  const parts = [];
  let reading = !label;
  let anchor = "";
  for (let i = 0; i < tokens.length; i++) {
    const token = tokens[i];
    if (token.type === "footnote_block_open") break;
    if (token.type === "heading_open" && token.tag === "h1") {
      i++;
      continue;
    }
    if (token.type === "heading_open" && token.tag === "h2") {
      if (reading) break;
      const heading = inlineText(tokens[++i]);
      if (heading.toLowerCase() === label.toLowerCase()) {
        reading = true;
        anchor = "#" + sectionAnchor(heading);
      }
      continue;
    }
    if (!reading) continue;
    if (token.type === "inline") parts.push(inlineText(token));
    if (token.type === "fence" || token.type === "code_block") parts.push(token.content);
  }
  const text = parts.join(" ").replace(/\s+/g, " ").trim();
  const lower = text.toLowerCase();
  const terms = [query, ...(best.matched_keywords || [])];
  const term = terms.find(value => lower.includes(value.toLowerCase()));
  const start = term ? Math.max(0, lower.indexOf(term.toLowerCase()) - 32) : 0;
  const excerpt = (start ? "…" : "") + text.slice(start, start + 110) + (text.length > start + 110 ? "…" : "");
  return { id: wiki.id, title: wiki.title, href: wikiURL(wiki.id) + anchor, label, excerpt };
}

function readWiki(wiki) {
  const env = { wikiID: wiki.id, episodeLinks: new Map() };
  const tokens = markdown.parse(wiki.content, env);
  const outline = [];
  for (let index = 0; index < tokens.length; index++) {
    const heading = tokens[index];
    if (heading.type !== "heading_open" || heading.tag !== "h2") continue;
    const label = inlineText(tokens[index + 1]);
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
      <p><span class="accent">$ </span>npx ayestar login</p>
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

function wikiEditor(page) {
  // Preserve Markdown formatting in the title, which isn't in the display title.
  const firstLine = page.content.indexOf("\n");
  const title = page.content.slice(2, firstLine);
  const body = page.content.slice(firstLine + 1).replace(/^\n/, "");
  const version = "sha256:" + createHash("sha256").update(page.content).digest("hex");
  return `<form id="wiki-editor" action="${wikiURL(page.id)}" method="post" data-version="${version}" hidden>
    <h1>Edit wiki</h1>
    <label>Title<input name="title" required value="${escape(title)}"></label>
    <label>Content (Markdown)<textarea name="body" rows="18" required aria-describedby="edit-help">
${escape(body)}</textarea></label>
    <p id="edit-help">Start with a summary. Keep at least one inline citation like <code>[^1]</code> and its definition under the final <code>## References</code> heading.
      <a href="/episodes" target="_blank" rel="noopener">Find episode citations ↗</a></p>
    <p class="error" role="alert"></p>
    <div class="actions"><button class="button primary" type="submit">Save changes</button>
      <button class="button" type="button" id="cancel-edit">Cancel</button></div>
  </form>`;
}

export function renderPage(wikis, selected, missing, problem) {
  const library = wikis.length ? `
    <aside class="library" aria-label="Wikis">
      <div class="library-head"><h2>Wikis</h2><span>${wikis.length}</span></div>
      <div class="search">
        <label for="wiki-filter" class="visually-hidden">Search wikis</label>
        <input type="search" id="wiki-filter" placeholder="Search wikis" autocomplete="off" maxlength="500" aria-controls="wiki-list wiki-matches">
        <kbd aria-hidden="true">/</kbd>
      </div>
      <nav aria-label="Pages">
        <p id="wiki-status" role="status"></p>
        <ul id="wiki-matches" hidden></ul>
        <ul id="wiki-list">${wikis.map(wiki => `
          <li data-wiki="${escape(wiki.id)}">
            <a href="${wikiURL(wiki.id)}"${wiki.id === selected?.id ? ' aria-current="page"' : ""}>${escape(wiki.title)}</a>
          </li>`).join("")}
        </ul>
      </nav>
    </aside>` : "";

  let article;
  let context = "";
  if (selected) {
    const wiki = readWiki(selected);
    article = `<article class="wiki">
      <div class="wiki-actions" hidden>
        <button class="button" type="button" id="edit-wiki">Edit wiki</button>
        <button class="button" type="button" id="delete-wiki" data-title="${escape(selected.title)}"
          data-links="${selected.backlinks?.length || 0}">Delete</button>
      </div>
      <p id="delete-error" class="error" role="alert" hidden></p>
      ${wiki.html}</article>` + wikiEditor(selected);
    const backlinks = (selected.backlinks || []).map(link => ({ title: link.title, href: wikiURL(link.wiki_id) }));
    const sources = selected.episode_ids?.length ?? 0;
    context = '<aside class="context" aria-label="Page details">'
      + `<section aria-labelledby="meta-heading"><h2 id="meta-heading">Details</h2>
      <dl class="wiki-meta"><dt>Created</dt><dd>${timestamp(selected.created_at)}</dd>
      <dt>Last edited</dt><dd>${timestamp(selected.updated_at)}</dd>
      <dt>Sources</dt><dd>${sources} ${sources === 1 ? "episode" : "episodes"}</dd></dl></section>`
      + navigation("contents-heading", "On this page", wiki.outline)
      + navigation("backlinks-heading", "Linked from", backlinks)
      + "</aside>";
  } else if (problem) {
    article = empty("Your wikis couldn’t load.", problem);
  } else if (missing) {
    article = empty("Wiki not found.", "It may have been deleted or merged. Choose another wiki.");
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

function episodeRow({ id, content, citation, recorded_at, conversation_id, captured_after }) {
  const metadata = { id, citation, recorded_at, conversation_id, captured_after };
  return `<li>
    <p class="episode-text">${escape(content)}</p>
    <div class="episode-info">
      ${timestamp(recorded_at)}
      <button type="button" data-episode="${escape(JSON.stringify(metadata))}" aria-haspopup="dialog" hidden>Details</button>
    </div>
  </li>`;
}

function advancedFilters(params, query) {
  const fields = [
    ["from", "From", "date"],
    ["to", "Through", "date"],
    ["phrase", "Exact phrase", "text"],
    ["id", "Episode ID or citation", "text"],
    ["conversation", "Conversation ID", "text"],
  ];
  const active = fields.filter(([name]) => params.get(name)?.trim()).length;
  const clear = query ? "/episodes?q=" + encodeURIComponent(query) : "/episodes";
  return `<details class="advanced"${active ? " open" : ""}>
    <summary>Advanced${active ? " (" + active + ")" : ""}</summary>
    <div class="episode-filters">
      ${fields.map(([name, label, type]) => `<label>${label}
        <input form="episode-search" type="${type}" name="${name}" value="${escape(params.get(name) || "")}"${type === "text" ? ' maxlength="500"' : ""}>
      </label>`).join("")}
      <div class="actions">
        <button class="button" type="submit" form="episode-search">Apply filters</button>
        <a href="${escape(clear)}">Clear filters</a>
      </div>
    </div>
  </details>`;
}

export function renderEpisodes(params, result, problem) {
  const query = params.get("q")?.trim() || "";
  const offset = Number(params.get("offset"));
  const hasFilters = ["from", "to", "phrase", "id", "conversation"].some(key => params.get(key)?.trim());
  const heading = query ? "Best matches" : params.get("id") ? "Saved episode"
    : params.get("conversation") ? "From this conversation" : hasFilters ? "Matching episodes" : "Recent episodes";
  const filtered = query || hasFilters || offset || problem;
  const link = (start, label) => {
    const search = new URLSearchParams(params);
    search.set("offset", start);
    return `<a href="/episodes?${escape(search.toString())}">${label}</a>`;
  };
  const count = result?.episodes.length;
  const emptyText = hasFilters ? "No episodes match. Try removing a filter."
    : filtered ? "Nothing found. Try a different name or describe what you remember."
    : "Your memories will appear here as you save them.";
  const body = problem ? `<p class="error" role="alert">${escape(problem)}</p>` : count
    ? `<ol class="episode-list">${result.episodes.map(episodeRow).join("")}</ol>`
    : `<p class="problem">${offset ? link(0, "Back to the first page") : emptyText}</p>`;
  return pageLayout({
    title: "Episodes · A*", episodesCurrent: ' aria-current="page"', layoutClass: " single",
    article: `<section class="episodes">
      <h1>Search your memories</h1>
      <form id="episode-search" action="/episodes" role="search">
        <svg viewBox="0 0 24 24" width="20" height="20" aria-hidden="true">
          <circle cx="10" cy="10" r="7"/><path d="m15 15 6 6"/>
        </svg>
        <input type="search" aria-label="Search episodes" name="q" value="${escape(query)}" maxlength="500">
        <button type="submit">Search</button>
      </form>
      ${advancedFilters(params, query)}
      <div class="episode-heading">
        <h2>${problem ? "Episodes" : heading}</h2>
        ${filtered ? '<a href="/episodes">All episodes</a>' : ""}
      </div>
      ${result?.fallback ? '<p class="problem">Search by meaning is temporarily unavailable. Showing matches for individual words.</p>' : ""}
      ${body}
      <nav class="actions" aria-label="Episode pages">
        ${count && offset ? link(Math.max(0, offset - pageSize), "Previous") : ""}
        ${result?.has_more ? link(result.next_offset, "Next") : ""}
      </nav>
    </section>`,
  });
}

const reportMarkdown = new MarkdownIt({ html: false });
const eventNames = {
  episode_reconciliation: "Reconciling new episodes", wiki_maintenance: "Updating your wiki",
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
    article: '<section class="activity"><h1>Activity</h1>' + body + "</section>",
  });
}

// Scope navigation, source links and editor/search form actions together.
// Markdown text is escaped before this point. Assets and sign-in stay global.
export function scopePage(html, id, name) {
  if (!id) return html;
  return html.replace("<body>", '<body data-network="' + escape(id) + '">')
    .replace('popovertarget="network-menu" hidden>', 'popovertarget="network-menu" aria-label="Network: ' + escape(name) + '">')
    .replace('<span id="network-current">Networks<', '<span id="network-current">' + escape(name) + "<")
    .replace(/(<(?:a|form) [^>]*?>)/g, tag => tag.replace(
      / (href|action|data-episode-url)="\/(?=(?:wikis\/|episodes\b|activity\b|"))/g,
      ' $1="/n/' + encodeURIComponent(id) + '/'));
}
