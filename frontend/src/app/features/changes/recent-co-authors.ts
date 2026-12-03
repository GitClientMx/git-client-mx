import { CoAuthorEntry } from '../../shared/co-authors';
import { readStoredJson, writeStoredJson } from '../../shared/storage';

const RECENT_CO_AUTHORS_KEY = 'commit.recentCoAuthors';
export const RECENT_CO_AUTHORS_LIMIT = 20;

/** Eerder gekozen mede-auteurs, nieuwste eerst; leeg als de browseropslag niet werkt. */
export function loadRecentCoAuthors(): CoAuthorEntry[] {

  try {
    const parsed = readStoredJson(RECENT_CO_AUTHORS_KEY) as Partial<CoAuthorEntry>[] | null;

    if (!Array.isArray(parsed)) {
      return [];
    }

    return parsed
      .filter((item): item is CoAuthorEntry => typeof item?.name === 'string' && typeof item?.email === 'string')
      .map((item) => ({ name: item.name, email: item.email, commits: 0 }));
  } catch {
    return [];
  }
}

/** Bewaart de gekozen mede-auteurs, hoogstens RECENT_CO_AUTHORS_LIMIT. */
export function saveRecentCoAuthors(authors: readonly CoAuthorEntry[]): void {

  writeStoredJson(RECENT_CO_AUTHORS_KEY, authors.slice(0, RECENT_CO_AUTHORS_LIMIT));
}
