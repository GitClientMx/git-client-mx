import { formatSize, listText, plural } from './format';

describe('format', () => {
  it('telt met het juiste woord', () => {
    expect(plural(1, 'file')).toBe('1 file');
    expect(plural(3, 'file')).toBe('3 files');
    expect(plural(2, 'stash', 'stashes')).toBe('2 stashes');
  });

  it('somt op zoals in een zin', () => {
    expect(listText([])).toBe('');
    expect(listText(['go.mod'])).toBe('go.mod');
    expect(listText(['composer.json', 'package.json'])).toBe('composer.json and package.json');
    expect(listText(['composer.json', 'package.json', 'go.mod'])).toBe('composer.json, package.json and go.mod');
  });
});

describe('formatSize', () => {
  it('kiest een eenheid die mensen lezen', () => {
    expect(formatSize(1)).toBe('1 byte');
    expect(formatSize(512)).toBe('512 bytes');
    expect(formatSize(1536)).toBe('1.5 KB');
    expect(formatSize(10 * 1024 * 1024)).toBe('10 MB');
    expect(formatSize(150.4 * 1024 * 1024)).toBe('150 MB');
    expect(formatSize(1.26 * 1024 * 1024 * 1024)).toBe('1.3 GB');
  });
});
