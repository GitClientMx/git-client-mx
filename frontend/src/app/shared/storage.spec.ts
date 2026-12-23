import { TestBed } from '@angular/core/testing';

import { readStored, readStoredJson, storedFlag, storedNumber, storedSignal, storedText, writeStored, writeStoredJson } from './storage';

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

  it('begint een onthouden signal met wat er bewaard is, en bewaart elke nieuwe waarde', () => {
    writeStored('kleur', 'blauw');

    const kleur = TestBed.runInInjectionContext(() => storedSignal('kleur', (stored) => stored ?? 'rood'));

    expect(kleur()).toBe('blauw');
    kleur.set('groen');
    TestBed.tick();
    expect(readStored('kleur')).toBe('groen');
  });

  it('valt terug op de standaard voor een vlag, een getal en een tekst', () => {
    writeStored('aan', 'false');
    writeStored('breedte', 'onzin');

    const [aan, uit, breedte, naam] = TestBed.runInInjectionContext(() => [storedFlag('aan', true), storedFlag('uit', false), storedNumber('breedte', 340), storedText('naam')] as const);

    expect(aan()).toBe(false);
    expect(uit()).toBe(false);
    expect(breedte()).toBe(340);
    expect(naam()).toBe('');

    breedte.set(420);
    uit.set(true);
    TestBed.tick();
    expect(readStored('breedte')).toBe('420');
    expect(readStored('uit')).toBe('true');
  });
});
