import { ReservedProblem } from '../../core/wails/backend';
import { healthReport } from '../../testing/fake-health';
import { HealthCheckId, HealthSection, autoCrlfText, healthSections, isHealthy } from './health-report';

function section(sections: HealthSection[], id: HealthCheckId): HealthSection {

  const found = sections.find((candidate) => candidate.id === id);

  if (found === undefined) {
    throw new Error(`geen sectie ${id}`);
  }

  return found;
}

describe('healthSections', () => {
  it('meldt een gezonde repository als in orde, met alle zeven controles', () => {
    const sections = healthSections(healthReport());

    expect(sections.map((s) => s.id)).toEqual(['longPaths', 'caseCollisions', 'normalization', 'reservedNames', 'lineEndings', 'largeFiles', 'lfs']);
    expect(sections.every((s) => s.tone === 'ok' && s.explanation === '')).toBe(true);
    expect(isHealthy(sections)).toBe(true);
  });

  it('noemt te lange paden op Windows een probleem zolang core.longpaths uit staat', () => {
    const paths = [{ path: 'heel/lang/pad.txt', length: 263 }];
    const off = section(healthSections(healthReport({ longPaths: { paths, count: 3 } })), 'longPaths');

    expect(off.tone).toBe('warning');
    expect(off.summary).toBe('3 paths are too long for Windows');
    expect(off.explanation).toContain('259 characters');
    expect(off.explanation).toContain('C:\\repo');
    expect(off.items).toEqual([{ paths: ['heel/lang/pad.txt'], detail: '263 characters' }]);
    expect(off.more).toBe(2);

    const on = section(healthSections(healthReport({ longPaths: { enabled: true, paths, count: 1 } })), 'longPaths');

    expect(on.tone).toBe('info');
    expect(on.summary).toBe('1 path is longer than Windows normally allows');
    expect(isHealthy(healthSections(healthReport({ longPaths: { enabled: true, paths, count: 1 } })))).toBe(true);
  });

  it('waarschuwt elders voor Windows-collega’s', () => {
    const report = healthReport({ windows: false, longPaths: { base: 'C:\\repo', paths: [{ path: 'x', length: 300 }], count: 1 } });
    const long = section(healthSections(report), 'longPaths');

    expect(long.tone).toBe('warning');
    expect(long.summary).toBe('1 path would be too long for Windows');
    expect(long.explanation).toContain('Colleagues on Windows');
    expect(section(healthSections(healthReport({ windows: false })), 'longPaths').summary).toBe('No path would be too long for Windows.');
  });

  it('toont namen die alleen in Unicode-normalisatie verschillen, met hun vorm', () => {
    const groups = [{ paths: ['caf\u00e9.txt', 'cafe\u0301.txt'], forms: ['composed', 'decomposed'] }];
    const found = section(healthSections(healthReport({ normalization: { groups, count: 3 } })), 'normalization');

    expect(found.tone).toBe('warning');
    expect(found.summary).toBe('3 groups of names differ only in Unicode normalization');
    expect(found.explanation).toContain('macOS');
    expect(found.items).toEqual([{ paths: groups[0].paths, detail: 'one character per letter (NFC) / letter plus loose accent (NFD)' }]);
    expect(found.more).toBe(2);
    expect(isHealthy(healthSections(healthReport({ normalization: { groups, count: 3 } })))).toBe(false);
    expect(section(healthSections(healthReport()), 'normalization').tone).toBe('ok');
  });

  it('verwijst bij CRLF onder een regel naar Renormalize files', () => {
    const found = section(healthSections(healthReport({ lineEndings: { crlf: [{ path: 'a.txt', mixed: false }], crlfCount: 1 } })), 'lineEndings');

    expect(found.tone).toBe('info');
    expect(found.explanation).toContain('Renormalize files');
  });

  it('toont botsende namen per groep', () => {
    const groups = [{ paths: ['Docs/', 'docs/'] }, { paths: ['README', 'readme'] }];
    const collisions = section(healthSections(healthReport({ caseCollisions: { groups, count: 2 } })), 'caseCollisions');

    expect(collisions.tone).toBe('warning');
    expect(collisions.summary).toBe('2 groups of names differ only in upper and lower case');
    expect(collisions.items).toEqual([
      { paths: ['Docs/', 'docs/'], detail: '' },
      { paths: ['README', 'readme'], detail: '' },
    ]);
  });

  it('zegt per gereserveerde naam wat er mis is', () => {
    const paths = [
      { path: 'aux.txt', name: 'aux.txt', problem: ReservedProblem.ReservedDevice },
      { path: 'trail.', name: 'trail.', problem: ReservedProblem.ReservedEnding },
      { path: 'nul/', name: 'nul', problem: ReservedProblem.ReservedDevice },
      { path: 'q?.txt', name: 'q?.txt', problem: ReservedProblem.ReservedCharacter },
    ];
    const reserved = section(healthSections(healthReport({ reservedNames: { paths, count: 4 } })), 'reservedNames');

    expect(reserved.summary).toBe('4 names are not allowed on Windows');
    expect(reserved.items.map((item) => item.detail)).toEqual(['device name', 'ends in a dot or space', 'device name', 'character not allowed']);
    expect(reserved.explanation).toContain('invalid path');
  });

  it('stelt een .gitattributes voor als tekstbestanden geen regel hebben', () => {
    const crlf = [{ path: 'a.txt', mixed: false }, { path: 'b.txt', mixed: true }];
    const report = healthReport({ lineEndings: { unruled: 7, crlf, crlfCount: 2, gitattributes: '', proposal: '* text=auto\n' } });
    const lines = section(healthSections(report), 'lineEndings');

    expect(lines.tone).toBe('warning');
    expect(lines.summary).toBe('7 text files have no line-ending rule');
    expect(lines.explanation).toContain('you see it first');
    expect(lines.explanation).toContain('2 files are stored with CRLF.');
    expect(lines.items).toEqual([
      { paths: ['a.txt'], detail: 'CRLF' },
      { paths: ['b.txt'], detail: 'mixed CRLF and LF' },
    ]);

    // Zonder voorstel (.gitattributes is geen gewoon bestand): zelf de regel toevoegen.
    const manual = section(healthSections(healthReport({ lineEndings: { unruled: 1, proposal: '' } })), 'lineEndings');

    expect(manual.summary).toBe('1 text file has no line-ending rule');
    expect(manual.explanation).toContain('Add a line "* text=auto"');
  });

  it('noemt bestanden met CRLF onder een regel iets om te weten', () => {
    const lines = section(healthSections(healthReport({ lineEndings: { crlf: [{ path: 'a.txt', mixed: false }], crlfCount: 1 } })), 'lineEndings');

    expect(lines.tone).toBe('info');
    expect(lines.summary).toBe('1 file is stored with CRLF.');
    expect(lines.explanation).toContain('git add --renormalize .');
  });

  it('toont grote bestanden met grootte en soort', () => {
    const files = [
      { path: 'video.bin', size: 52 * 1024 * 1024, binary: true },
      { path: 'dump.sql', size: 12.5 * 1024 * 1024, binary: false },
    ];
    const large = section(healthSections(healthReport({ largeFiles: { files, count: 3 } })), 'largeFiles');

    expect(large.tone).toBe('warning');
    expect(large.summary).toBe('3 files are larger than 10 MB');
    expect(large.items).toEqual([
      { paths: ['video.bin'], detail: '52 MB, binary' },
      { paths: ['dump.sql'], detail: '12.5 MB, text' },
    ]);
    expect(large.more).toBe(1);
    expect(large.explanation).toContain('Git LFS');
    expect(large.explanation).toContain('git lfs track');
  });

  it('zegt bij grote bestanden eerst git-lfs te installeren als het ontbreekt', () => {
    const files = [{ path: 'video.bin', size: 52 * 1024 * 1024, binary: true }];
    const large = section(healthSections(healthReport({ largeFiles: { files, count: 1 }, lfs: { installed: false, version: '' } })), 'largeFiles');

    expect(large.explanation).toContain('Git LFS is not installed');
    expect(large.explanation).not.toContain('git lfs track');
  });

  it('meldt LFS zonder git-lfs als iets om op te lossen', () => {
    expect(section(healthSections(healthReport()), 'lfs')).toMatchObject({ tone: 'ok', summary: 'This repository does not use Git LFS.' });
    expect(section(healthSections(healthReport({ lfs: { used: true } })), 'lfs').summary).toContain('git-lfs/3.7.1 is installed');

    const missing = section(healthSections(healthReport({ lfs: { used: true, installed: false, version: '' } })), 'lfs');

    expect(missing.tone).toBe('warning');
    expect(missing.explanation).toContain('git lfs pull');
  });
});

describe('autoCrlfText', () => {
  it('zegt waar core.autocrlf staat', () => {
    expect(autoCrlfText(healthReport())).toBe('core.autocrlf is true (system config).');
    expect(autoCrlfText(healthReport({ lineEndings: { autoCrlf: 'input', autoCrlfScope: '' } }))).toBe('core.autocrlf is input.');
    expect(autoCrlfText(healthReport({ lineEndings: { autoCrlf: '', autoCrlfScope: '' } }))).toContain('not set');
  });
});
