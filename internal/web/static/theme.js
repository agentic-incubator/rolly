/* Light or dark. rolly follows the computer until you press the sun or moon; after that this
   browser remembers your choice. It runs before the page is drawn, so there is no flash. */
(() => {
  const root = document.documentElement, KEY = 'rolly-theme';
  const system = () => matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light';
  let chosen = null;
  try { chosen = localStorage.getItem(KEY); } catch { /* a browser may refuse to remember */ }
  if (chosen === 'light' || chosen === 'dark') root.dataset.theme = chosen;

  function name() {
    const to = (root.dataset.theme || system()) === 'dark' ? 'light' : 'dark';
    for (const b of document.querySelectorAll('.themeBtn')) { b.setAttribute('aria-label', 'Switch to ' + to + ' mode'); b.title = 'Switch to ' + to + ' mode'; }
  }
  document.addEventListener('DOMContentLoaded', () => {
    name();
    matchMedia('(prefers-color-scheme: dark)').addEventListener('change', name);
    for (const b of document.querySelectorAll('.themeBtn')) b.addEventListener('click', () => {
      root.dataset.theme = (root.dataset.theme || system()) === 'dark' ? 'light' : 'dark';
      try { localStorage.setItem(KEY, root.dataset.theme); } catch { /* it lasts until the page is left */ }
      name();
    });
  });
})();
