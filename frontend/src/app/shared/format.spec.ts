import { listText, plural } from './format';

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
