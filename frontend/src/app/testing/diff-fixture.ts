import { DiffLine, FileDiff, LineKind } from '../core/wails/backend';

function line(kind: LineKind, content: string, oldNumber: number, newNumber: number): DiffLine {

  return { kind, content, oldNumber, newNumber, noNewline: false };
}

/**
 * Een diff met twee hunks:
 *
 *  0: @@ -1,3 +1,3 @@   een / -twee / +TWEE / drie
 *  1: @@ -20,2 +20,3 @@ twintig / +nieuw / eenentwintig
 */
export const TWO_HUNKS: FileDiff = {
  oldPath: 'a.txt',
  newPath: 'a.txt',
  binary: false,
  tooLarge: false,
  oldMode: '',
  newMode: '',
  submodule: null,
  lfs: null,
  hunks: [
    {
      header: '@@ -1,3 +1,3 @@',
      oldStart: 1,
      oldLines: 3,
      newStart: 1,
      newLines: 3,
      lines: [line(LineKind.LineContext, 'een', 1, 1), line(LineKind.LineDeleted, 'twee', 2, 0), line(LineKind.LineAdded, 'TWEE', 0, 2), line(LineKind.LineContext, 'drie', 3, 3)],
    },
    {
      header: '@@ -20,2 +20,3 @@',
      oldStart: 20,
      oldLines: 2,
      newStart: 20,
      newLines: 3,
      lines: [line(LineKind.LineContext, 'twintig', 20, 20), line(LineKind.LineAdded, 'nieuw', 0, 21), line(LineKind.LineContext, 'eenentwintig', 21, 22)],
    },
  ],
};
