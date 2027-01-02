// Lightweight hash routing for the console: the URL mirrors the active page
// and the selected room (rooms page workbench) so reloads, deep links and
// browser/Android back navigation work without adding a router dependency.
export const ROUTE_PAGES = ['rooms', 'profiles', 'components', 'console', 'diagnostics', 'settings', 'more'];

// Older links (#/home, #/accounts, #/faq) keep working and land on the page
// that replaced them.
const LEGACY_PAGES = { home: 'rooms', accounts: 'rooms', faq: 'settings' };

// A selected room always uses #/rooms/<1-based account number>.
export function routeToHash(route) {
  const accountIndex = route?.accountIndex;
  if (Number.isInteger(accountIndex) && accountIndex >= 0) {
    return `#/rooms/${accountIndex + 1}`;
  }
  const page = ROUTE_PAGES.includes(route?.page) ? route.page : 'rooms';
  return `#/${page}`;
}

export function parseLocation(hash) {
  const raw = String(hash || '')
    .replace(/^#\/?/, '')
    .replace(/\/+$/, '');
  if (!raw) return { page: 'rooms', accountIndex: null };
  const [head, second] = raw.split('/');
  const page = LEGACY_PAGES[head] || head;
  if (!ROUTE_PAGES.includes(page)) return { page: 'rooms', accountIndex: null };
  if (page === 'rooms' && second !== undefined) {
    const parsed = Number(second);
    if (Number.isInteger(parsed) && parsed >= 1) return { page: 'rooms', accountIndex: parsed - 1 };
    return { page: 'rooms', accountIndex: null };
  }
  return { page, accountIndex: null };
}
