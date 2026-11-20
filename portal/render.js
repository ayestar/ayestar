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

markdown.renderer.rules.footnote_anchor = (tokens, index, options, env, renderer) => {
  const anchor = renderer.rules.footnote_anchor_name(tokens, index, options, env, renderer);
  const subID = tokens[index].meta.subId;
  const suffix = subID > 0 ? ":" + subID : "";
  return ' <a href="#fnref' + anchor + suffix + '" class="footnote-backref">Back to text</a>';
};

function readWiki(content) {
  const env = {};
  const tokens = markdown.parse(content, env);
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

export function renderPage(wikis, selected, missing, problem) {
  const library = wikis.length ? `
    <div class="filter">
      <input type="search" id="wiki-filter" aria-label="Filter wikis by title" placeholder="Find a wiki" autocomplete="off">
    </div>
    <nav aria-label="Wikis">
      <ul id="wiki-list">${wikis.map(wiki => `
        <li data-wiki="${escape(wiki.id)}">
          <a href="${wikiURL(wiki.id)}"${wiki.id === selected?.id ? ' aria-current="page"' : ""}>${escape(wiki.title)}</a>
        </li>`).join("")}
      </ul>
      <p id="no-results" class="no-results" role="status" hidden>No wikis match.</p>
    </nav>` : "";

  let article;
  let context = "";
  if (selected) {
    const wiki = readWiki(selected.content);
    article = '<article class="wiki">' + wiki.html + "</article>";
    const backlinks = (selected.backlinks || []).map(link => ({ title: link.title, href: wikiURL(link.wiki_id) }));
    const details = navigation("contents-heading", "On this page", wiki.outline)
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
  return layout.replace(/\{\{(\w+)\}\}/g, (_, name) => content[name]);
}
