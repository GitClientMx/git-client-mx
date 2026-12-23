import { signal } from '@angular/core';

import { ListCursor } from './list-cursor';

function key(name: string): KeyboardEvent {

  return new KeyboardEvent('keydown', { key: name, cancelable: true });
}

describe('ListCursor', () => {

  it('loopt met de pijltjes rond, en wijst de regel aan voor aria-activedescendant', () => {

    const items = signal(['a', 'b', 'c']);
    const cursor = new ListCursor(items, (index) => `option-${index}`);

    expect(cursor.current()).toBe('a');
    expect(cursor.activeId()).toBe('option-0');

    cursor.keydown(key('ArrowUp'));
    expect(cursor.current()).toBe('c');
    expect(cursor.activeId()).toBe('option-2');

    cursor.keydown(key('ArrowDown'));
    expect(cursor.index()).toBe(0);
  });

  it('staat weer bovenaan bij een nieuwe zoekopdracht, en na reset', () => {

    const filter = signal('');
    const items = signal(['a', 'b', 'c']);
    const cursor = new ListCursor(items, (index) => `option-${index}`, filter);

    cursor.set(2);
    expect(cursor.current()).toBe('c');

    filter.set('x');
    expect(cursor.index()).toBe(0);

    cursor.set(1);
    cursor.reset();
    expect(cursor.index()).toBe(0);
  });

  it('geeft Enter de regel onder de cursor, en zegt welke toetsen voor de lijst waren', () => {

    const items = signal(['a', 'b']);
    const cursor = new ListCursor(items, (index) => `option-${index}`);
    const enter = vi.fn();
    const escape = vi.fn();
    const down = key('ArrowDown');

    expect(cursor.keydown(down, { enter, escape })).toBe(true);
    expect(down.defaultPrevented).toBe(true);
    cursor.keydown(key('Enter'), { enter, escape });
    expect(enter).toHaveBeenCalledWith('b');

    cursor.keydown(key('Escape'), { enter, escape });
    expect(escape).toHaveBeenCalled();
    expect(cursor.keydown(key('a'), { enter, escape })).toBe(false);
  });

  it('is leeg bij een lege lijst', () => {

    const cursor = new ListCursor(signal<string[]>([]), (index) => `option-${index}`);
    const enter = vi.fn();

    expect(cursor.current()).toBeNull();
    expect(cursor.activeId()).toBeNull();
    cursor.keydown(key('Enter'), { enter });
    expect(enter).toHaveBeenCalledWith(null);
  });
});
