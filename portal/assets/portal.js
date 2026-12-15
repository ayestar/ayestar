const localTime = new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeStyle: "long" });

function viewerTime(value) {
  const date = new Date(value);
  return value && Number.isFinite(date.getTime()) ? localTime.format(date) : value;
}

const shortTime = new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeStyle: "short" });
for (const time of document.querySelectorAll("time[datetime]")) {
  time.textContent = time.closest(".episode-list") ? shortTime.format(new Date(time.dateTime)) : viewerTime(time.dateTime);
}

// Theme toggle: switches between light and dark and remembers the choice.
// (theme.js applies it before the page paints.)
const themeToggle = document.querySelector("#theme-toggle");
if (themeToggle) {
  const root = document.documentElement;
  const label = () => themeToggle.setAttribute("aria-label",
    root.dataset.theme === "light" ? "Switch to dark theme" : "Switch to light theme");
  label();
  themeToggle.addEventListener("click", () => {
    root.dataset.theme = root.dataset.theme === "light" ? "dark" : "light";
    try { localStorage.setItem("theme", root.dataset.theme); } catch {}
    label();
  });
  new MutationObserver(label).observe(root, { attributes: true, attributeFilter: ["data-theme"] });
}

const episodeDialog = document.querySelector("#episode-dialog");
const filter = document.querySelector("#wiki-filter");
const search = document.querySelector("#episode-search");
const editor = document.querySelector("#wiki-editor");

if (editor) {
  const article = document.querySelector(".wiki");
  const edit = document.querySelector("#edit-wiki");
  const cancel = editor.querySelector("#cancel-edit");
  const save = editor.querySelector('[type="submit"]');
  const error = editor.querySelector(".error");
  const title = editor.elements.namedItem("title");
  const body = editor.elements.namedItem("body");
  const changed = () => title.value !== title.defaultValue || body.value !== body.defaultValue;
  const warn = event => {
    if (changed()) {
      event.preventDefault();
      event.returnValue = true;
    }
  };
  const remove = document.querySelector("#delete-wiki");
  const deleteError = document.querySelector("#delete-error");
  article.querySelector(".wiki-actions").hidden = false;
  remove.addEventListener("click", async () => {
    const links = Number(remove.dataset.links);
    const warning = links ? `\n\n${links === 1 ? "One other wiki links" : links + " other wikis link"} here. Those links will stop working.` : "";
    if (!confirm(`Delete “${remove.dataset.title}”?\n\nThis permanently deletes the wiki. Your original episodes will stay saved.${warning}`)) return;
    remove.disabled = edit.disabled = true;
    deleteError.hidden = true;
    try {
      const response = await fetch(editor.action, {
        method: "DELETE", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ version: editor.dataset.version }),
      });
      if (response.status === 401) throw new Error("Sign in again to delete this wiki.");
      const result = await response.json();
      if (!response.ok) throw new Error(result.error);
      location.replace("/");
    } catch (error) {
      deleteError.textContent = error.message || "Couldn’t confirm deletion. Reload to check the wiki.";
      deleteError.hidden = false;
      remove.disabled = edit.disabled = false;
    }
  });
  edit.addEventListener("click", () => {
    article.hidden = true;
    editor.hidden = false;
    title.focus();
    window.addEventListener("beforeunload", warn);
  });
  cancel.addEventListener("click", () => {
    if (changed() && !confirm("Discard your changes?")) return;
    window.removeEventListener("beforeunload", warn);
    editor.reset();
    error.textContent = "";
    editor.hidden = true;
    article.hidden = false;
    edit.focus();
  });
  editor.addEventListener("submit", async event => {
    event.preventDefault();
    if (save.disabled) return;
    if (!changed()) return cancel.click();
    save.disabled = cancel.disabled = title.readOnly = body.readOnly = true;
    save.textContent = "Saving…";
    error.textContent = "";
    try {
      const response = await fetch(editor.action, {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ title: title.value, body: body.value, version: editor.dataset.version }),
      });
      if (response.status === 401) {
        error.textContent = "Sign in again in another tab, then retry your save.";
        return;
      }
      const result = await response.json();
      if (!response.ok) {
        error.textContent = result.error || "Couldn’t save your changes.";
        return;
      }
      window.removeEventListener("beforeunload", warn);
      location.replace(editor.action);
    } catch {
      error.textContent = "Couldn’t confirm the save. Keep your draft and try again.";
    } finally {
      save.disabled = cancel.disabled = title.readOnly = body.readOnly = false;
      save.textContent = "Save changes";
    }
  });
}

if (search) {
  const submit = search.querySelector("button");
  search.addEventListener("submit", () => { submit.textContent = "Searching…"; });
  window.addEventListener("pageshow", () => { submit.textContent = "Search"; });
  const input = search.elements.namedItem("q");
  search.addEventListener("click", event => {
    if (event.target === search) input.focus();
  });
  const clearFilters = document.querySelector(".episode-filters a");
  clearFilters.addEventListener("click", () => {
    const query = input.value.trim();
    clearFilters.href = query ? "/episodes?q=" + encodeURIComponent(query) : "/episodes";
  });
  search.addEventListener("formdata", ({ formData }) => {
    for (const key of ["from", "to"]) {
      const day = formData.get(key);
      if (!day) continue;
      const local = new Date(day + (key === "from" ? "T00:00:00" : "T23:59:59"));
      formData.set(key + "Offset", local.getTimezoneOffset());
    }
    for (const key of [...formData.keys()]) {
      if (!formData.get(key).trim()) formData.delete(key);
    }
  });
}

if (filter) {
  const rows = Array.from(document.querySelectorAll("#wiki-list li"));
  const matches = document.querySelector("#wiki-matches");
  const status = document.querySelector("#wiki-status");
  const current = document.querySelector("#wiki-list [aria-current]")?.parentElement.dataset.wiki;
  let timer;
  let request;

  function resultRow(hit) {
    const row = document.createElement("li");
    const link = document.createElement("a");
    link.href = hit.href;
    if (hit.id === current) link.setAttribute("aria-current", "page");
    for (const [name, value] of [["title", hit.title], ["section", hit.label], ["excerpt", hit.excerpt]]) {
      if (!value) continue;
      const line = document.createElement("span");
      line.className = name;
      line.textContent = value;
      link.append(line);
    }
    row.append(link);
    return row;
  }

  async function searchPages(query, signal) {
    timer = undefined;
    try {
      const response = await fetch("/wiki-search?q=" + encodeURIComponent(query), { signal });
      if (!response.ok) throw new Error("Wiki search failed");
      const result = await response.json();
      if (signal.aborted) return;
      matches.replaceChildren(...result.matches.map(resultRow));
      matches.hidden = !matches.childElementCount;
      // Keep partial title and ID matches that whole-word ranking missed.
      const ranked = new Set(result.matches.map(hit => hit.id));
      for (const row of rows) {
        if (ranked.has(row.dataset.wiki)) row.hidden = true;
      }
      const count = ranked.size + rows.filter(row => !row.hidden).length;
      status.textContent = count ? count + (count === 1 ? " wiki" : " wikis") : "No wikis found.";
      if (result.fallback) status.textContent += " Search by meaning is unavailable. Matching words only.";
    } catch {
      if (!signal.aborted) status.textContent = "Couldn’t search content. Showing title and ID matches only.";
    }
  }

  function updateSearch() {
    clearTimeout(timer);
    timer = undefined;
    request?.abort();
    const query = filter.value.trim();
    const terms = query.toLowerCase().split(/\s+/);
    for (const row of rows) {
      const name = (row.textContent + " " + row.dataset.wiki).toLowerCase();
      row.hidden = !terms.every(term => name.includes(term));
    }
    matches.hidden = true;
    matches.replaceChildren();
    status.textContent = "";
    if (!query) return;
    status.textContent = "Searching all wikis…";
    request = new AbortController();
    timer = setTimeout(() => searchPages(query, request.signal), 400);
  }

  filter.addEventListener("input", updateSearch);
  filter.addEventListener("keydown", event => {
    if (event.isComposing) return;
    if (event.key === "Enter" && filter.value.trim()) {
      event.preventDefault();
      if (timer) {
        clearTimeout(timer);
        searchPages(filter.value.trim(), request.signal);
      } else {
        const first = matches.querySelector("a") || rows.find(row => !row.hidden)?.querySelector("a");
        first?.click();
      }
    }
    if (event.key === "Escape") {
      filter.value = "";
      updateSearch();
      filter.blur();
    }
  });
  window.addEventListener("pageshow", () => {
    if (filter.value && !matches.childElementCount) updateSearch();
  });
}

const searchField = filter || search?.elements.namedItem("q");
if (searchField) {
  document.addEventListener("keydown", event => {
    if (episodeDialog?.open ||
        event.key !== "/" || event.ctrlKey || event.metaKey || event.altKey ||
        (event.target instanceof Element && event.target.closest("input, textarea, select, [contenteditable]"))) return;
    event.preventDefault();
    searchField.focus();
  });
}

const episodeContent = document.querySelector("#episode-content");
const episodeMetadata = document.querySelector("#episode-metadata");
let episodeRequest;
let episodeLink;

const episodeWhen = document.querySelector("#episode-when");
const episodeActions = document.querySelector("#episode-actions");
const conversationLink = document.querySelector("#episode-conversation");
const copyCitation = episodeActions.querySelector(".copy-citation");

copyCitation.addEventListener("click", async () => {
  const citation = copyCitation.dataset.citation;
  try {
    await navigator.clipboard.writeText(citation);
    if (copyCitation.dataset.citation === citation) copyCitation.textContent = "Copied";
  } catch {
    copyCitation.textContent = "Copy failed";
  }
});

function openEpisode(trigger) {
  episodeRequest?.abort();
  episodeLink = trigger;
  episodeContent.textContent = "Loading source…";
  episodeContent.scrollTop = 0;
  episodeWhen.textContent = "";
  episodeMetadata.hidden = episodeActions.hidden = true;
  episodeMetadata.replaceChildren();
  episodeDialog.showModal();
  episodeDialog.scrollTop = 0;
}

function showEpisode(episode) {
  episodeContent.textContent = episode.content;
  if (episodeWhen) episodeWhen.textContent = viewerTime(episode.recorded_at) || "";
  const fields = [
    ["Recorded at", viewerTime(episode.recorded_at)],
    ["Episode ID", episode.id],
    ["Citation", episode.citation],
    ["Conversation ID", episode.conversation_id],
    ["Captured after", episode.captured_after],
  ];

  for (const [label, value] of fields) {
    if (!value) continue;
    const term = document.createElement("dt");
    term.textContent = label;
    const description = document.createElement("dd");
    description.textContent = value;
    episodeMetadata.append(term, description);
  }
  episodeMetadata.hidden = !episodeMetadata.childElementCount;
  conversationLink.hidden = !episode.conversation_id;
  if (episode.conversation_id) conversationLink.href = "/episodes?conversation=" + encodeURIComponent(episode.conversation_id);
  copyCitation.hidden = !episode.citation || !navigator.clipboard;
  copyCitation.dataset.citation = episode.citation || "";
  copyCitation.textContent = "Copy citation";
  episodeActions.hidden = conversationLink.hidden && copyCitation.hidden;
}

if (typeof episodeDialog?.showModal === "function") {
  for (const button of document.querySelectorAll(".episode-list [data-episode]")) {
    button.hidden = false;
    button.addEventListener("click", () => {
      openEpisode(button);
      const content = button.closest("li").querySelector(".episode-text").textContent;
      showEpisode({ ...JSON.parse(button.dataset.episode), content });
    });
  }

  episodeDialog.addEventListener("close", () => {
    if (episodeDialog.open) return;
    episodeRequest?.abort();
    episodeLink?.focus({ preventScroll: true });
  });

  document.querySelector(".wiki")?.addEventListener("click", async event => {
    const link = event.target.closest("a[data-episode-url]");
    if (!link || event.defaultPrevented || event.button !== 0 ||
        event.metaKey || event.ctrlKey || event.altKey || event.shiftKey) return;

    event.preventDefault();
    openEpisode(link);
    const request = new AbortController();
    episodeRequest = request;
    try {
      const response = await fetch(link.dataset.episodeUrl, {
        headers: { Accept: "application/json" },
        signal: request.signal,
      });
      if (response.status === 404) {
        if (!request.signal.aborted) episodeContent.textContent = "This source is no longer available.";
        return;
      }
      if (!response.ok) throw new Error("Episode request failed");
      const episode = await response.json();
      if (!request.signal.aborted) showEpisode(episode);
    } catch {
      if (!request.signal.aborted) episodeContent.textContent = "The source couldn’t load. Close this and try again.";
    }
  });
}
