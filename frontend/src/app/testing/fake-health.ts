import { HealthReport, MaintenanceStatus, SparseTree } from '../core/wails/backend';

/** Wat een test aan een rapport verandert: per controle een deel. */
export interface HealthOverrides {
  files?: number;
  windows?: boolean;
  longPaths?: Partial<HealthReport['longPaths']>;
  caseCollisions?: Partial<HealthReport['caseCollisions']>;
  normalization?: Partial<HealthReport['normalization']>;
  reservedNames?: Partial<HealthReport['reservedNames']>;
  lineEndings?: Partial<HealthReport['lineEndings']>;
  largeFiles?: Partial<HealthReport['largeFiles']>;
  lfs?: Partial<HealthReport['lfs']>;
}

/**
 * Een rapport van de gezondheidscontrole van een gezonde repository op Windows, met 12 bestanden;
 * `overrides` verandert per controle wat de test nodig heeft. Los van fake-backend.ts, dat alle
 * weergaven delen.
 */
export function healthReport(overrides: HealthOverrides = {}): HealthReport {

  return {
    files: overrides.files ?? 12,
    windows: overrides.windows ?? true,
    longPaths: { enabled: false, base: 'C:\\repo', fileLimit: 259, folderLimit: 247, paths: [], count: 0, ...overrides.longPaths },
    caseCollisions: { groups: [], count: 0, ...overrides.caseCollisions },
    normalization: { groups: [], count: 0, ...overrides.normalization },
    reservedNames: { paths: [], count: 0, ...overrides.reservedNames },
    lineEndings: {
      autoCrlf: 'true',
      autoCrlfScope: 'system',
      textFiles: 10,
      unruled: 0,
      crlf: [],
      crlfCount: 0,
      gitattributes: '* text=auto\n',
      proposal: '',
      ...overrides.lineEndings,
    },
    largeFiles: { threshold: 10 * 1024 * 1024, files: [], count: 0, ...overrides.largeFiles },
    lfs: { used: false, installed: true, version: 'git-lfs/3.7.1', ...overrides.lfs },
  };
}

/** De status van het onderhoud van een gewone repository op Windows: niets aan, wat losse objecten. */
export function maintenanceStatus(overrides: Partial<MaintenanceStatus> = {}): MaintenanceStatus {

  return {
    objects: { loose: 120, looseBytes: 480 * 1024, packed: 3400, packs: 2, packBytes: 12 * 1024 * 1024, prunable: 0, garbage: 0, garbageBytes: 0 },
    partial: false,
    fsmonitor: { enabled: false, custom: '', supported: true },
    untrackedCache: { enabled: false, custom: '', supported: true },
    background: { registered: false, scheduler: 'a scheduled task in Task Scheduler' },
    optimiseTasks: ['commit-graph', 'loose-objects', 'incremental-repack'],
    ...overrides,
  };
}

/** De mappen van een kleine repository, met sparse checkout uit. */
export function sparseTree(overrides: Partial<SparseTree> = {}): SparseTree {

  return {
    enabled: false,
    cone: false,
    selected: [],
    dirs: ['docs', 'docs/guide', 'src', 'src/app', 'src/lib'],
    truncated: false,
    partial: false,
    ...overrides,
  };
}
