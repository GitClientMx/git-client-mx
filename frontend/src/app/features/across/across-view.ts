import { AcrossRow } from '../../core/state/across-store';
import { hasForgePart } from './across-text';

/**
 * De samenvatting van Across repositories (canvas D26): de totalen over alle repositories, en per regel of er iets voor jou is.
 */

export interface AcrossTotals {
  review: number;
  mine: number;
  issues: number;
  /** Repositories met commits die nog niet op hun upstream staan. */
  toPush: number;
  /** Hoe het eigen werk heet bij de forges: "pull request", of "merge request" als ze dat allemaal zo noemen. */
  name: string;
}

/** Wat de forge van een regel te tellen heeft; `null` als de forge niets weet (geen token, geen forge). */
export function countsOf(row: AcrossRow): { review: number; mine: number; issues: number } | null {

  const forge = row.repository?.forge;

  if (forge === undefined || !hasForgePart(forge)) {
    return null;
  }

  return { review: forge.review.length, mine: forge.mine.length, issues: forge.issues.length };
}

/** Of een regel iets voor jou heeft: een review, een eigen request, een issue, of commits om te pushen. */
export function wantsYou(row: AcrossRow): boolean {

  const counts = countsOf(row);

  return (counts !== null && counts.review + counts.mine + counts.issues > 0) || (row.repository?.local?.ahead ?? 0) > 0;
}

/** Of een regel iets heeft om open te klappen: de requests en issues zelf. */
export function hasItems(row: AcrossRow): boolean {

  const counts = countsOf(row);

  return counts !== null && counts.review + counts.mine + counts.issues > 0;
}

/** De totalen over alle regels, voor de vier vakken bovenaan. */
export function totalsOf(rows: readonly AcrossRow[]): AcrossTotals {

  const totals: AcrossTotals = { review: 0, mine: 0, issues: 0, toPush: 0, name: 'pull request' };
  const names = new Set<string>();

  for (const row of rows) {
    const counts = countsOf(row);

    if (counts !== null) {
      totals.review += counts.review;
      totals.mine += counts.mine;
      totals.issues += counts.issues;
      names.add(row.repository?.forge.name ?? '');
    }

    if ((row.repository?.local?.ahead ?? 0) > 0) {
      totals.toPush++;
    }
  }

  if (names.size === 1 && names.has('merge request')) {
    totals.name = 'merge request';
  }

  return totals;
}

/** De kleur van de stip voor de CI: groen, rood, blauw of grijs. */
export function ciTone(row: AcrossRow): 'passed' | 'failed' | 'running' | 'none' {

  const state = row.repository?.forge.ci?.state;

  return state === 'passed' || state === 'failed' || state === 'running' ? state : 'none';
}
