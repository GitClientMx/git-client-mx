import { TestBed } from '@angular/core/testing';

import { captureShortcut, parseShortcut, Shortcut, Shortcuts } from './shortcuts';

describe('Shortcuts', () => {

  beforeEach(() => localStorage.clear());

  function press(init: KeyboardEventInit): Shortcut | string | null {

    return captureShortcut(new KeyboardEvent('keydown', init));
  }

  it('leest een label terug, ook met een komma of een spatie als toets', () => {
    expect(parseShortcut('Ctrl+Shift+F')).toEqual({ key: 'f', shift: true, label: 'Ctrl+Shift+F' });
    expect(parseShortcut('Ctrl+,')).toEqual({ key: ',', shift: false, label: 'Ctrl+,' });
    expect(parseShortcut('Ctrl+Space')).toEqual({ key: ' ', shift: false, label: 'Ctrl+Space' });
    expect(parseShortcut('F')).toBeNull();
  });

  it('vangt een toetsaanslag, en zegt waarom hij niet kan', () => {
    expect(press({ key: 'Control', ctrlKey: true })).toBeNull();
    expect(press({ key: 'F', ctrlKey: true, shiftKey: true })).toMatchObject({ label: 'Ctrl+Shift+F' });
    expect(press({ key: 'm', metaKey: true })).toMatchObject({ label: 'Ctrl+M' });
    expect(press({ key: 'm' })).toContain('Ctrl');
    expect(press({ key: 'm', ctrlKey: true, altKey: true })).toContain('Alt');
    expect(press({ key: 'c', ctrlKey: true })).toContain('system');
    expect(press({ key: 'C', ctrlKey: true, shiftKey: true })).toMatchObject({ label: 'Ctrl+Shift+C' });
  });

  it('begint met de standaardtoetsen', () => {
    const shortcuts = TestBed.inject(Shortcuts);

    expect(shortcuts.of('palette')?.label).toBe('Ctrl+K');
    expect(shortcuts.of('sync.push')?.label).toBe('Ctrl+Shift+P');
    expect(shortcuts.of('repository.close')).toBeUndefined();
    expect(shortcuts.isCustom('palette')).toBe(false);
  });

  it('zet, wist en herstelt een toets, en onthoudt dat per machine', () => {
    const shortcuts = TestBed.inject(Shortcuts);

    shortcuts.set('sync.push', parseShortcut('Ctrl+Shift+U')!);
    shortcuts.clear('sync.fetch');
    TestBed.tick();

    expect(shortcuts.of('sync.push')?.label).toBe('Ctrl+Shift+U');
    expect(shortcuts.of('sync.fetch')).toBeUndefined();
    expect(JSON.parse(localStorage.getItem('shortcuts') ?? '{}')).toEqual({ 'sync.push': 'Ctrl+Shift+U', 'sync.fetch': '' });

    shortcuts.restore('sync.fetch');
    shortcuts.set('sync.push', parseShortcut('Ctrl+Shift+P')!);
    TestBed.tick();

    expect(shortcuts.of('sync.fetch')?.label).toBe('Ctrl+Shift+F');
    expect(shortcuts.overrides()).toEqual({});
  });

  it('meldt een botsing en laat een toets overnemen', () => {
    const shortcuts = TestBed.inject(Shortcuts);
    const taken = parseShortcut('Ctrl+1')!;

    expect(shortcuts.conflict('view.history', taken)).toBe('view.changes');
    expect(shortcuts.conflict('view.changes', taken)).toBeUndefined();

    shortcuts.takeOver('view.history', taken, 'view.changes');

    expect(shortcuts.of('view.history')?.label).toBe('Ctrl+1');
    expect(shortcuts.of('view.changes')).toBeUndefined();

    shortcuts.reset();

    expect(shortcuts.of('view.changes')?.label).toBe('Ctrl+1');
  });

  it('negeert een kapotte opslag', () => {
    localStorage.setItem('shortcuts', '[1,2');

    expect(TestBed.inject(Shortcuts).overrides()).toEqual({});
  });
});
