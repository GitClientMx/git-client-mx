import { elapsedText, formatSize, listText, plural, shortHash, formatSeconds, timeAgo, nearDay } from './format';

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

describe('korte vormen', () => {
  const now = new Date(2026, 11, 3, 12, 0, 0);

  it('kort een hash af op zeven tekens', () => {
    expect(shortHash('0123456789abcdef')).toBe('0123456');
  });

  it('schrijft seconden en hoe lang geleden', () => {
    expect(formatSeconds(42)).toBe('42 s');
    expect(formatSeconds(125)).toBe('2 min 5 s');
    expect(elapsedText(42_000)).toBe('42 s');
    expect(elapsedText(72_000)).toBe('1:12');
    expect(timeAgo(new Date(now.getTime() - 30_000), now)).toBe('just now');
    expect(timeAgo(new Date(now.getTime() - 3 * 86_400_000), now)).toBe('3 days ago');
  });

  it('kent vandaag en gisteren', () => {
    expect(nearDay(new Date(2026, 11, 3, 1), now)).toBe('Today');
    expect(nearDay(new Date(2026, 11, 2, 23), now)).toBe('Yesterday');
    expect(nearDay(new Date(2026, 10, 30), now)).toBeNull();
  });
});
