import { readFileSync } from "node:fs";
import MarkdownIt from "markdown-it";
import footnote from "markdown-it-footnote";

const layout = readFileSync(new URL("./page.html", import.meta.url), "utf8");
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
    <aside class="library" aria-label="Wiki library">
      <div class="filter">
        <label for="wiki-filter">Filter wikis by title</label><br>
        <input type="search" id="wiki-filter" autocomplete="off">
      </div>
      <nav aria-label="Wikis">
        <ul id="wiki-list">${wikis.map(wiki => `
          <li data-wiki="${escape(wiki.id)}">
            <a href="${wikiURL(wiki.id)}"${wiki.id === selected?.id ? ' aria-current="page"' : ""}>${escape(wiki.title)}</a>
          </li>`).join("")}
        </ul>
        <p id="no-results" class="no-results" role="status" hidden>No wikis match.</p>
      </nav>
    </aside>` : "";

  let article;
  let context = "";
  if (selected) {
    const wiki = readWiki(selected);
    article = '<article class="wiki">' + wiki.html + "</article>";
    const backlinks = (selected.backlinks || []).map(link => ({ title: link.title, href: wikiURL(link.wiki_id) }));
    const details = `<section aria-labelledby="meta-heading"><h2 id="meta-heading">Page details</h2>
      <dl class="wiki-meta"><dt>Created</dt><dd>${timestamp(selected.created_at)}</dd>
      <dt>Last edited</dt><dd>${timestamp(selected.updated_at)}</dd>
      <dt>Sources</dt><dd>${selected.episode_ids?.length ?? 0} ${selected.episode_ids?.length === 1 ? "episode" : "episodes"}</dd></dl></section>`
      + navigation("contents-heading", "On this page", wiki.outline)
      + navigation("backlinks-heading", "Linked from", backlinks);
    if (details) context = '<aside class="context" aria-label="Page navigation">' + details + "</aside>";
  } else if (problem) {
    article = empty("Wiki library unavailable", problem);
  } else if (missing) {
    article = empty("Wiki unavailable", "Choose another wiki from the library.");
  } else {
    article = empty("Your library is empty", "Wikis will appear here as they’re saved.");
  }

  const content = { title: selected ? escape(selected.title) + " · mem" : "mem", library, article, context };
  return pageLayout(content);
}

const reportMarkdown = new MarkdownIt({ html: false });
const eventNames = {
  episode_reconciliation: "Episode reconciliation", wiki_maintenance: "Wiki maintenance",
  episode_count: "Queue depth", episode_age: "Oldest episode age", wiki_interval: "Wiki interval",
  started: "Started", completed: "Completed", failed: "Failed", canceled: "Canceled", triggered: "Triggered",
};

function renderEvent(event) {
  const duration = (Date.parse(event.at) - Date.parse(event.started_at)) / 1000;
  const fields = [
    ["Trigger", eventNames[event.reason] ?? event.reason],
    ["Queue at wake", event.pending_episodes],
    ["Harness", event.harness],
    ["Model", event.model],
    ["Duration", Number.isFinite(duration) ? Math.round(duration) + " s" : undefined],
    ["Harness cost", event.status === "started" || event.status === "triggered" ? undefined :
      typeof event.cost_usd === "number" ? usd.format(event.cost_usd) : "Unreported"],
    ["Run ID", event.run_id],
    ["Session", event.session_id],
  ];
  const details = fields.filter(([, v]) => v != null && v !== "").map(([k, v]) =>
    `<div><dt>${k}</dt><dd>${escape(String(v))}</dd></div>`).join("");
  return `<li><div class="event-heading"><h2>${escape(eventNames[event.dreamer] ?? event.dreamer)}</h2>
    <span>${escape(eventNames[event.status] ?? event.status)}</span></div>
    ${timestamp(event.at)}<dl class="event-meta">${details}</dl>
    ${event.report ? "<details><summary>Run report</summary>" + reportMarkdown.render(event.report) + "</details>" : ""}</li>`;
}

export function renderActivity(events, problem) {
  const body = problem ? "<p>" + escape(problem) + "</p>" : events.length
    ? '<ol class="events">' + events.map(renderEvent).join("") + "</ol>"
    : "<p>No Dreamer activity has been recorded yet.</p>";
  return pageLayout({ title: "Dreamer activity · mem", activityCurrent: ' aria-current="page"',
    article: '<section class="activity"><h1>Dreamer activity</h1>' + body + "</section>" });
}
