const KEY = 'wt-tac-sam-locks';
let matchId = 0;
let announced = new Set<string>();

/**
 * Returns true the first time a site locks in a match. Kept outside the map component and in
 * sessionStorage, so feed dropouts, tab switches and page reloads don't announce a site again.
 */
export function firstLockThisMatch(match: number, siteKey: string): boolean {
  if (match !== matchId) {
    matchId = match;
    announced = new Set();
    try {
      const saved = JSON.parse(sessionStorage.getItem(KEY) ?? 'null') as { match: number; sites: string[] } | null;
      if (saved?.match === match) announced = new Set(saved.sites);
    } catch {
      // No usable storage: this page still remembers
    }
  }
  if (announced.has(siteKey)) return false;
  announced.add(siteKey);
  try {
    sessionStorage.setItem(KEY, JSON.stringify({ match, sites: [...announced] }));
  } catch {
    // As above
  }
  return true;
}
