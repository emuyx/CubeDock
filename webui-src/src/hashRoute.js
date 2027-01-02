// Lightweight hash routing for the console: the URL mirrors the active page
// and the open account dashboard so reloads, deep links and browser/Android
// back navigation work without adding a router dependency.
export const ROUTE_PAGES = [
  'home',
  'accounts',
  'profiles',
  'components',
  'console',
  'diagnostics',
  'settings',
  'faq',
  'more',
];

// An open dashboard always uses #/accounts/<1-based account number>; the page
// underneath is the accounts page.
export function routeToHash(route) {
  const accountIndex = route?.accountIndex;
  if (Number.isInteger(accountIndex) && accountIndex >= 0) {
    return `#/accounts/${accountIndex + 1}`;
  }
  const page = ROUTE_PAGES.includes(route?.page) ? route.page : 'home';
  return `#/${page}`;
}

export function parseLocation(hash) {
  const raw = String(hash || '')
    .replace(/^#\/?/, '')
    .replace(/\/+$/, '');
  if (!raw) return { page: 'home', accountIndex: null };
  const [head, second] = raw.split('/');
  if (!ROUTE_PAGES.includes(head)) return { page: 'home', accountIndex: null };
  if (head === 'accounts' && second !== undefined) {
    const parsed = Number(second);
    if (Number.isInteger(parsed) && parsed >= 1) return { page: 'accounts', accountIndex: parsed - 1 };
    return { page: 'accounts', accountIndex: null };
  }
  return { page: head, accountIndex: null };
}
