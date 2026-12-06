// The Android host explicitly marks app mode; do not infer it from width alone
// so desktop browsers with narrow windows keep the desktop shell.
export function isAppMode() {
  if (typeof window === 'undefined') return false;
  if (window.cubedockApp) return true;
  // The Android WebView appends this token so app mode survives /login
  // redirects without depending on a query string.
  if (navigator.userAgent?.includes('CubeDockApp')) return true;
  try {
    if (new URLSearchParams(window.location.search).get('app') === '1') return true;
  } catch {
    // Ignore malformed URLs.
  }
  return document.documentElement?.dataset?.cubedockApp === '1';
}
