import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';

import { Lookup } from './lookup';

@Component({ template: '' })
class Empty {}

describe('Lookup', () => {

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideRouter([
        { path: 'dossiers/review', component: Empty },
        { path: 'history', component: Empty },
      ])],
    });
  });

  it('weet welke pagina open is, en of dat een weergave uit Look up is', async () => {
    const router = TestBed.inject(Router);
    const lookup = TestBed.inject(Lookup);

    await router.navigateByUrl('/dossiers/review?worktree=api-docs');

    expect(lookup.page()).toBe('dossiers');
    expect(lookup.entry()).toBeNull();

    await lookup.open('history');

    expect(router.url).toBe('/history');
    expect(lookup.page()).toBe('history');
    expect(lookup.entry()?.label).toBe('History');
  });
});
