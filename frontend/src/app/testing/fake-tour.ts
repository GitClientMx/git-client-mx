import { Tour, TourDir, TourMapStatus, TourProposal } from '../core/wails/backend';
import { hotspot } from './fake-hotspots';

const HEAD = 'f0e1d2c3'.repeat(5);

/** Een map met rustige cijfers; `overrides` verandert wat de test nodig heeft. */
export function tourDir(overrides: Partial<TourDir> = {}): TourDir {

  return {
    path: 'src',
    parent: '',
    depth: 1,
    commits: 20,
    authors: 3,
    top: { name: 'Ann', commits: 12 },
    last: { name: 'Bo', commits: 0 },
    lastChange: new Date('2026-11-20T12:00:00Z'),
    hotspots: [],
    samples: ['a1b2c3d4'.repeat(5)],
    ...overrides,
  };
}

/** Een kaart met twee mappen (een met een submap en een hotspot) en een paar dat samen verandert. */
export function tour(overrides: Partial<Tour> = {}): Tour {

  return {
    dirs: [
      tourDir({ hotspots: [hotspot({ path: 'src/engine.go', commits: 30 })] }),
      tourDir({ path: 'docs', commits: 5, authors: 1, top: { name: 'Cy', commits: 5 }, last: { name: 'Cy', commits: 0 }, samples: ['b2c3d4e5'.repeat(5)] }),
      tourDir({ path: 'src/core', parent: 'src', depth: 2, commits: 9, authors: 2 }),
    ],
    pairs: [{ a: 'docs', b: 'src', depth: 1, commits: 4, samples: ['c3d4e5f6'.repeat(5)] }],
    commits: 25,
    bulk: 0,
    truncated: false,
    months: 12,
    head: HEAD,
    headShort: 'f0e1d2c',
    headSubject: 'Tidy up',
    generatedAt: new Date('2026-11-22T10:00:00Z'),
    markdown: '# Map from history\n',
    ...overrides,
  };
}

/** Zonder kaart in ARCHITECTURE.md: niets te melden; `overrides` maakt er een verouderde kaart van. */
export function tourMapStatus(overrides: Partial<TourMapStatus> = {}): TourMapStatus {

  return { file: 'ARCHITECTURE.md', exists: false, hasMap: false, commit: '', date: '', behind: 0, days: 0, stale: false, ...overrides };
}

/** Een voorstel dat een nieuw ARCHITECTURE.md maakt. */
export function tourProposal(overrides: Partial<TourProposal> = {}): TourProposal {

  return {
    file: 'ARCHITECTURE.md',
    diff: '--- /dev/null\n+++ b/ARCHITECTURE.md\n@@ -0,0 +1,2 @@\n+# Architecture\n+\n',
    section: '<!-- map-from-history:end -->\n',
    status: tourMapStatus(),
    ...overrides,
  };
}
