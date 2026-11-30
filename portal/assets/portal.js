const localTime = new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeStyle: "long" });

function viewerTime(value) {
  const date = new Date(value);
  return value && Number.isFinite(date.getTime()) ? localTime.format(date) : value;
}

for (const time of document.querySelectorAll("time[datetime]")) {
  time.textContent = viewerTime(time.dateTime);
}

const episodeDialog = document.querySelector("#episode-dialog");
const filter = document.querySelector("#wiki-filter");

if (filter) {
  const rows = Array.from(document.querySelectorAll("#wiki-list li"));
  const empty = document.querySelector("#no-results");

  filter.addEventListener("input", () => {
    const terms = filter.value.trim().toLowerCase().split(/\s+/);
    for (const row of rows) {
      const name = (row.textContent + " " + row.dataset.wiki).toLowerCase();
      row.hidden = !terms.every(term => name.includes(term));
    }
    empty.hidden = rows.some(row => !row.hidden);
  });

  filter.addEventListener("keydown", event => {
    if (event.key === "Enter") {
      rows.find(row => !row.hidden)?.querySelector("a").click();
    }
    if (event.key === "Escape") {
      filter.value = "";
      filter.dispatchEvent(new Event("input"));
      filter.blur();
    }
  });

  document.addEventListener("keydown", event => {
    if (episodeDialog?.open ||
        event.key !== "/" || event.ctrlKey || event.metaKey || event.altKey ||
        (event.target instanceof Element && event.target.closest("input, textarea, select, [contenteditable]"))) return;
    event.preventDefault();
    filter.focus();
  });
}

const episodeContent = document.querySelector("#episode-content");
const episodeMetadata = document.querySelector("#episode-metadata");
let episodeRequest;
let episodeLink;

function showEpisode(episode) {
  episodeContent.textContent = episode.content;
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
}

if (typeof episodeDialog?.showModal === "function") {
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
    episodeRequest?.abort();
    episodeLink = link;
    episodeContent.textContent = "Loading episode…";
    episodeMetadata.hidden = true;
    episodeMetadata.replaceChildren();
    episodeDialog.showModal();
    const request = new AbortController();
    episodeRequest = request;
    try {
      const response = await fetch(link.dataset.episodeUrl, {
        headers: { Accept: "application/json" },
        signal: request.signal,
      });
      if (response.status === 404) {
        if (!request.signal.aborted) episodeContent.textContent = "Episode unavailable.";
        return;
      }
      if (!response.ok) throw new Error("Episode request failed");
      const episode = await response.json();
      if (!request.signal.aborted) showEpisode(episode);
    } catch {
      if (!request.signal.aborted) episodeContent.textContent = "Could not load the episode. Close this window and try again.";
    }
  });
}
