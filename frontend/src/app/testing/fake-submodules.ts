import { DiffLine, FileDiff, LineKind, Submodule, SubmoduleState } from '../core/wails/backend';
import { EMPTY_DIFF, REPOSITORY } from './fake-backend';

/** Een commit van 40 tekens die begint met `prefix`, zoals "a1b2c3d…". */
export function hash(prefix: string): string {

  return prefix.padEnd(40, '0');
}

/**
 * Een submodule sub/lib die op de vastgelegde commit staat; `overrides` verandert wat de test
 * nodig heeft. Los van fake-backend.ts, dat alle weergaven delen.
 */
export function submodule(overrides: Partial<Submodule> = {}): Submodule {

  const path = overrides.path ?? 'sub/lib';

  return {
    name: path,
    path,
    root: `${REPOSITORY.root}\\${path.replaceAll('/', '\\')}`,
    url: 'https://example.com/lib.git',
    gitmodulesUrl: '',
    branch: '',
    recorded: hash('a1b2c3d'),
    current: hash('a1b2c3d'),
    state: SubmoduleState.SubmoduleClean,
    modified: false,
    untracked: false,
    nested: false,
    parent: '',
    depth: 0,
    unsafeUrl: '',
    ...overrides,
  };
}

/** De diff van een submodule die van `old` naar `next` ging. */
export function submoduleDiff(old: string, next: string, dirty = false): FileDiff {

  return { ...EMPTY_DIFF, oldPath: 'sub/lib', newPath: 'sub/lib', submodule: { old, new: next, dirty } };
}

function line(kind: LineKind, content: string, oldNumber: number, newNumber: number): DiffLine {

  return { kind, content, oldNumber, newNumber, noNewline: false };
}

/** De diff van een bestand in Git LFS dat van `oldSize` naar `newSize` bytes ging, met de pointers als tekst. */
export function lfsDiff(oldSize: number, newSize: number): FileDiff {

  const oldOid = 'a'.repeat(64);
  const newOid = 'b'.repeat(64);

  return {
    ...EMPTY_DIFF,
    oldPath: 'data.bin',
    newPath: 'data.bin',
    hunks: [
      {
        header: '@@ -1,3 +1,3 @@',
        oldStart: 1,
        oldLines: 3,
        newStart: 1,
        newLines: 3,
        lines: [
          line(LineKind.LineContext, 'version https://git-lfs.github.com/spec/v1', 1, 1),
          line(LineKind.LineDeleted, `oid sha256:${oldOid}`, 2, 0),
          line(LineKind.LineDeleted, `size ${oldSize}`, 3, 0),
          line(LineKind.LineAdded, `oid sha256:${newOid}`, 0, 2),
          line(LineKind.LineAdded, `size ${newSize}`, 0, 3),
        ],
      },
    ],
    lfs: { old: { oid: oldOid, size: oldSize }, new: { oid: newOid, size: newSize } },
  };
}
