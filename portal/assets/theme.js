// Runs before the page paints (loaded without defer) so there is no flash of the
// wrong theme. A saved choice wins; otherwise follow the system setting, live.
(() => {
  const root = document.documentElement;
  const light = matchMedia("(prefers-color-scheme: light)");
  const saved = () => {
    try {
      const value = localStorage.getItem("theme");
      return value === "light" || value === "dark" ? value : null;
    } catch {
      return null;
    }
  };
  const apply = () => { root.dataset.theme = saved() || (light.matches ? "light" : "dark"); };
  apply();
  light.addEventListener("change", apply);
})();
