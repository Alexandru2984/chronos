// Applies the saved theme before first paint. A separate file keeps the CSP
// free of inline scripts.
(function () {
  var saved = null;
  try {
    saved = window.localStorage.getItem('chronos.theme');
  } catch (e) {
    saved = null;
  }
  var dark = saved === 'dark' || (saved !== 'light' && window.matchMedia('(prefers-color-scheme: dark)').matches);
  document.documentElement.classList.toggle('dark', dark);
})();
