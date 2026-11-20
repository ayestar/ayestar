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
    if (event.key !== "/" || event.ctrlKey || event.metaKey || event.altKey ||
        (event.target instanceof Element && event.target.closest("input, textarea, select, [contenteditable]"))) return;
    event.preventDefault();
    filter.focus();
  });
}
