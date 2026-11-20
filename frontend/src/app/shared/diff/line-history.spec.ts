import { FileNavigation } from '../../core/state/file-navigation';
import { functionLineAbove, functionName } from './function-line';
import { functionLabel, lineHistoryActions } from './line-history';

describe('functionName', () => {
  it('vindt de naam in de kopregel van een functie', () => {
    expect(functionName('func (s *HistoryService) Blame(ctx context.Context) (Blame, error) {')).toBe('Blame');
    expect(functionName('func Een() {')).toBe('Een');
    expect(functionName('export async function loadAll(root: string) {')).toBe('loadAll');
    expect(functionName('def load(self, path):')).toBe('load');
    expect(functionName('void Foo::bar(int x) {')).toBe('bar');
    expect(functionName('export class BlamePage {')).toBe('BlamePage');
    expect(functionName('type Blame struct {')).toBe('Blame');
  });

  it('ziet geen functie in andere regels', () => {
    expect(functionName('import (')).toBeNull();
    expect(functionName('package git')).toBeNull();
    expect(functionName('var (')).toBeNull();
    expect(functionName('Gewone tekst zonder haakjes')).toBeNull();
  });
});

describe('functionLineAbove', () => {
  const lines = ['package a', '', 'import (', '\t"fmt"', ')', '', 'func Een() {', '\tfmt.Println(1)', '}', 'var x = 1'];

  it('neemt de kopregel boven een regel, of de regel zelf', () => {
    expect(functionLineAbove(lines, 7)).toBe('func Een() {');
    expect(functionLineAbove(lines, 6)).toBe('func Een() {');
  });

  it('geeft niets in een regel die zelf geen functie is, of in import', () => {
    expect(functionLineAbove(lines, 3)).toBeNull();
    expect(functionLineAbove(lines, 9)).toBeNull();
    expect(functionLineAbove(lines, 0)).toBeNull();
  });

  it('noemt een functie zonder naam bij het begin van haar regel', () => {
    expect(functionLabel('Een()')).toBe('Een');
    expect(functionLabel('x'.repeat(70))).toBe(`${'x'.repeat(59)}…`);
  });
});

describe('lineHistoryActions', () => {
  const navigation = { showBlame: vi.fn().mockResolvedValue(undefined) };
  const nav = navigation as unknown as FileNavigation;
  const sources = { old: { path: 'oud.go', rev: 'p'.repeat(40) }, new: { path: 'nieuw.go', rev: 'c'.repeat(40) }, fn: { path: 'nieuw.go', rev: 'c'.repeat(40) } };

  beforeEach(() => navigation.showBlame.mockClear());

  it('volgt de nieuwe kant als die er is, en anders de oude', () => {
    const [lines, fn] = lineHistoryActions({ old: { start: 2, end: 3 }, new: { start: 4, end: 6 }, functionLine: 'func Een() {' }, sources, nav);

    expect([lines.label, lines.hint, fn.label, fn.hint]).toEqual(['History of these lines', 'Lines 4–6', 'History of this function', 'Een']);
    lines.run();
    expect(navigation.showBlame).toHaveBeenCalledWith('nieuw.go', 'c'.repeat(40), { lines: { start: 4, end: 6 } });
    fn.run();
    expect(navigation.showBlame).toHaveBeenCalledWith('nieuw.go', 'c'.repeat(40), { fn: 'func Een() {' });

    const [deleted] = lineHistoryActions({ old: { start: 2, end: 2 }, new: null, functionLine: '' }, sources, nav);

    expect([deleted.label, deleted.hint]).toEqual(['History of this line', 'Line 2']);
    deleted.run();
    expect(navigation.showBlame).toHaveBeenLastCalledWith('oud.go', 'p'.repeat(40), { lines: { start: 2, end: 2 } });
  });

  it('zet het item uit als die kant geen geschiedenis heeft, en biedt zonder functie het invoerveld', () => {
    const actions = lineHistoryActions({ old: null, new: { start: 4, end: 4 }, functionLine: '' }, { ...sources, new: null }, nav);

    expect(actions.map((action) => [action.label, action.disabled ?? false])).toEqual([
      ['History of these lines', true],
      ['History of a function…', false],
    ]);
    actions[1].run();
    expect(navigation.showBlame).toHaveBeenCalledWith('nieuw.go', 'c'.repeat(40), { fn: '' });
  });

  it('rekent regels eerst om als hun bron dat vraagt, zoals de index bij een verwijderde regel', async () => {
    const resolve = vi.fn().mockResolvedValue({ start: 7, end: 8 });
    const [deleted] = lineHistoryActions({ old: { start: 9, end: 10 }, new: null, functionLine: '' }, { ...sources, old: { ...sources.old, resolve } }, nav);

    deleted.run();

    await vi.waitFor(() => expect(navigation.showBlame).toHaveBeenCalledWith('oud.go', 'p'.repeat(40), { lines: { start: 7, end: 8 } }));
    expect(resolve).toHaveBeenCalledWith({ start: 9, end: 10 });
  });

  it('opent Blame niet als de omrekening niet kan', async () => {
    const resolve = vi.fn().mockResolvedValue(null);
    const [deleted] = lineHistoryActions({ old: { start: 1, end: 1 }, new: null, functionLine: '' }, { ...sources, old: { ...sources.old, resolve } }, nav);

    deleted.run();

    await vi.waitFor(() => expect(resolve).toHaveBeenCalled());
    expect(navigation.showBlame).not.toHaveBeenCalled();
  });

  it('toont op de kop van een hunk alleen de functie', () => {
    const actions = lineHistoryActions({ old: null, new: null, functionLine: 'func Een() {' }, sources, nav);

    expect(actions.map((action) => action.label)).toEqual(['History of this function']);
  });
});
