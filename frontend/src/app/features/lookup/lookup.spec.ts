import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';

import { Lookup, lookupPath } from './lookup';

@Component({ template: '' })
class Empty {}

describe('Lookup', () => {

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [
        provideRouter([
          { path: 'dossiers/review', component: Empty },
          { path: 'history', component: Empty },
          { path: 'history', outlet: 'lookup', component: Empty },
          { path: 'look-up', outlet: 'lookup', component: Empty },
        ]),
      ],
    });
  });

  it('leest het pad in de outlet van het zijpaneel', () => {
    const router = TestBed.inject(Router);

    expect(lookupPath(router.parseUrl('/dossiers(lookup:history)'))).toBe('history');
    expect(lookupPath(router.parseUrl('/dossiers'))).toBeNull();
  });

  it('opent en sluit het paneel en houdt de query van het dossier eronder', async () => {
    const router = TestBed.inject(Router);
    const lookup = TestBed.inject(Lookup);

    await router.navigateByUrl('/dossiers/review?worktree=api-docs');
    await lookup.open('history');

    expect(router.url).toBe('/dossiers/review(lookup:history)?worktree=api-docs');
    expect(lookup.path()).toBe('history');
    expect(lookup.entry()?.label).toBe('History');
    expect(lookup.page()).toBe('dossiers');

    await lookup.toggle();

    expect(router.url).toBe('/dossiers/review?worktree=api-docs');
    expect(lookup.isOpen()).toBe(false);

    await lookup.toggle();

    expect(lookup.path()).toBe('look-up');
    expect(lookup.entry()).toBeNull();
  });

  it('zet wat in het paneel staat over naar een pagina', async () => {
    const router = TestBed.inject(Router);
    const lookup = TestBed.inject(Lookup);

    await router.navigateByUrl('/dossiers/review(lookup:history)');
    await lookup.asPage();

    expect(router.url).toBe('/history');
    expect(lookup.isOpen()).toBe(false);
  });
});
