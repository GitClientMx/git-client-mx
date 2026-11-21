import { DiffHotspots, Hotspot, HotspotReport, RiskLevel } from '../core/wails/backend';

/** Een hotspot met een rustig bestand als standaard; `overrides` verandert wat de test nodig heeft. */
export function hotspot(overrides: Partial<Hotspot> = {}): Hotspot {

  return {
    path: 'src/parser.go',
    commits: 3,
    authors: 1,
    fixes: 0,
    reverts: 0,
    added: 30,
    deleted: 10,
    size: 2048,
    lastChange: new Date('2026-11-10T12:00:00Z'),
    risk: RiskLevel.RiskLow,
    score: 0,
    reasons: [],
    ...overrides,
  };
}

/** Een rapport met een hoog, een middelhoog en een laag bestand. */
export function hotspotReport(overrides: Partial<HotspotReport> = {}): HotspotReport {

  const files = [
    hotspot({ path: 'src/engine.go', commits: 30, authors: 6, fixes: 7, reverts: 1, size: 150_000, risk: RiskLevel.RiskHigh, score: 7, reasons: ['changed in 30 commits'] }),
    hotspot({ path: 'src/router.go', commits: 10, authors: 2, fixes: 2, risk: RiskLevel.RiskMedium, score: 2, reasons: ['changed in 10 commits', '2 fix or revert commits'] }),
    hotspot({ path: 'README.md', commits: 2, authors: 1 }),
  ];

  return { files, total: files.length, commits: 42, bulk: 0, truncated: false, months: 12, ...overrides };
}

/** De hotspots onder de bestanden van een diff. */
export function diffHotspots(files: Hotspot[] = []): DiffHotspots {

  return { files, high: files.filter((file) => file.risk === RiskLevel.RiskHigh).length };
}
