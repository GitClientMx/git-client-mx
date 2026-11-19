import { FileDiff, LineKind } from '../../core/wails/backend';
import { lineSegments, tokenize, wordDiff } from './word-diff';

function line(kind: LineKind, content: string): FileDiff['hunks'][number]['lines'][number] {

  return { kind, content, oldNumber: 0, newNumber: 0, noNewline: false };
}

describe('wordDiff', () => {
  it('splitst in woorden, witruimte en leestekens', () => {
    expect(tokenize('foo(bar, 12)  ok')).toEqual(['foo', '(', 'bar', ',', ' ', '12', ')', '  ', 'ok']);
    expect(tokenize('één élève')).toEqual(['één', ' ', 'élève']);
  });

  it('markeert alleen wat binnen de regel veranderde', () => {
    expect(wordDiff('timeout = 60', 'timeout = 90')).toEqual({
      before: [{ text: 'timeout = ', changed: false }, { text: '60', changed: true }],
      after: [{ text: 'timeout = ', changed: false }, { text: '90', changed: true }],
    });
  });

  it('geeft niets terug voor regels die helemaal anders zijn, gelijk zijn of te lang', () => {
    expect(wordDiff('import foo', 'return 42;')).toBeNull();
    expect(wordDiff('zelfde', 'zelfde')).toBeNull();
    expect(wordDiff('a'.repeat(600), 'b')).toBeNull();
  });

  it('koppelt verwijderde en toegevoegde regels in een hunk', () => {
    const diff: FileDiff = {
      oldPath: 'a.ini',
      newPath: 'a.ini',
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
          lines: [line(LineKind.LineContext, 'naam = demo'), line(LineKind.LineDeleted, 'log = info'), line(LineKind.LineAdded, 'log = warn'), line(LineKind.LineAdded, 'extra = ja')],
        },
      ],
    };

    const segments = lineSegments(diff);

    expect(segments.get('0:1')).toEqual([{ text: 'log = ', changed: false }, { text: 'info', changed: true }]);
    expect(segments.get('0:2')).toEqual([{ text: 'log = ', changed: false }, { text: 'warn', changed: true }]);
    // Een toegevoegde regel zonder tegenhanger: geen markering per woord.
    expect(segments.has('0:3')).toBe(false);
    expect(segments.has('0:0')).toBe(false);
  });
});
