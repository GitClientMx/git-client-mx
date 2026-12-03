import { ApplicationRef, Injector, runInInjectionContext, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { onRepositoryChange } from './on-repository-change';

describe('onRepositoryChange', () => {

  function listen(initial: string | null): { root: ReturnType<typeof signal<string | null>>; seen: (string | null)[]; opened: () => number } {

    const root = signal(initial);
    const seen: (string | null)[] = [];
    let opened = 0;

    runInInjectionContext(TestBed.inject(Injector), () => onRepositoryChange(root, (next) => seen.push(next), { whenOpen: () => opened++ }));
    TestBed.inject(ApplicationRef).tick();

    return { root, seen, opened: () => opened };
  }

  it('meldt alleen een wissel, niet de stand bij het aanmaken', () => {
    const { root, seen, opened } = listen('a');

    expect(seen).toEqual([]);
    expect(opened()).toBe(1);

    root.set('b');
    TestBed.inject(ApplicationRef).tick();
    root.set(null);
    TestBed.inject(ApplicationRef).tick();

    expect(seen).toEqual(['b', null]);
  });

  it('doet bij het aanmaken niets zonder repository', () => {
    const { opened } = listen(null);

    expect(opened()).toBe(0);
  });
});
