// Runs synchronously in <head> before the app module so the first paint already
// uses the right theme instead of the dark :root default (avoids a dark flash
// in light mode). Mirrors the preference logic in App.jsx: explicit stored
// theme wins, then the Android host's system theme (WebView's
// prefers-color-scheme follows the app theme, not the system setting), then
// matchMedia. Kept as a classic script because the console CSP only allows
// script-src 'self' (no inline scripts).
(function () {
  try {
    var stored = window.localStorage.getItem('cubedock-theme');
    var resolved = stored === 'dark' || stored === 'light' ? stored : '';
    if (!resolved) {
      var nativeTheme = '';
      try {
        var bridge = window.CubeDockNative;
        if (bridge && typeof bridge.systemTheme === 'function') {
          nativeTheme = String(bridge.systemTheme() || '');
        }
      } catch (error) {
        nativeTheme = '';
      }
      if (nativeTheme === 'light' || nativeTheme === 'dark') {
        resolved = nativeTheme;
      } else {
        resolved =
          typeof window.matchMedia === 'function' && window.matchMedia('(prefers-color-scheme: light)').matches
            ? 'light'
            : 'dark';
      }
    }
    document.documentElement.dataset.theme = resolved;
    var meta = document.querySelector('meta[name="theme-color"]');
    if (meta) meta.setAttribute('content', resolved === 'light' ? '#f6f6f8' : '#0c0c0f');
  } catch (error) {
    // Leave the default dark theme in place when anything is unavailable.
  }
})();
