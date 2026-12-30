const themeButton = document.querySelector("[data-theme-toggle]");
const themeKey = "id-x-color-theme";
const savedTheme = (() => {
  try { return localStorage.getItem(themeKey); } catch { return null; }
})();
const initialTheme = savedTheme === "light" || savedTheme === "dark"
  ? savedTheme
  : (window.matchMedia?.("(prefers-color-scheme: dark)").matches ? "dark" : "light");

function applyTheme(theme) {
  document.documentElement.dataset.theme = theme;
  if (themeButton) {
    const nextTheme = theme === "dark" ? "light" : "dark";
    themeButton.setAttribute("aria-label", "Switch to " + nextTheme + " mode");
    themeButton.innerHTML = theme === "dark"
      ? '<span aria-hidden="true">☀</span><span class="theme-toggle-label">Light mode</span>'
      : '<span aria-hidden="true">☾</span><span class="theme-toggle-label">Dark mode</span>';
  }
  document.querySelector('meta[name="theme-color"]')?.setAttribute("content", theme === "dark" ? "#15111e" : "#6d42c7");
}
applyTheme(initialTheme);
themeButton?.addEventListener("click", () => {
  const next = document.documentElement.dataset.theme === "dark" ? "light" : "dark";
  applyTheme(next);
  try { localStorage.setItem(themeKey, next); } catch { /* Theme still works for this page view. */ }
});
