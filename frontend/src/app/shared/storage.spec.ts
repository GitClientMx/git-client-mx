import { readStored, readStoredJson, writeStored, writeStoredJson } from './storage';

describe('storage', () => {
  beforeEach(() => localStorage.clear());

  afterEach(() => vi.restoreAllMocks());

  it('bewaart tekst en JSON, en haalt weg met null', () => {
    writeStored('a', 'x');
    writeStoredJson('b', { n: 1 });

    expect(readStored('a')).toBe('x');
    expect(readStoredJson('b')).toEqual({ n: 1 });

    writeStored('a', null);
    expect(readStored('a')).toBeNull();
  });

  it('geeft null bij kapotte JSON en slikt een opslag die niet werkt', () => {
    localStorage.setItem('b', '{');
    expect(readStoredJson('b')).toBeNull();

    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('vol');
    });
    expect(() => writeStored('a', 'x')).not.toThrow();
  });
});
