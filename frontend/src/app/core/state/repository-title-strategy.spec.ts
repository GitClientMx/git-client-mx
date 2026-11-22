import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Router, TitleStrategy, provideRouter } from '@angular/router';

import { createFakeBackend, provideFakeBackend } from '../../testing/fake-backend';
import { RepositoryStore } from './repository-store';
import { RepositoryTitleStrategy } from './repository-title-strategy';

@Component({ template: '' })
class EmptyPage {}

describe('RepositoryTitleStrategy', () => {
  let router: Router;
  let store: RepositoryStore;

  beforeEach(async () => {
    TestBed.configureTestingModule({
      providers: [
        provideFakeBackend(createFakeBackend()),
        provideRouter([
          { path: 'dossiers', component: EmptyPage, title: 'Dossiers — Git Client MX' },
          { path: 'changes', component: EmptyPage },
        ]),
        { provide: TitleStrategy, useExisting: RepositoryTitleStrategy },
      ],
    });
    router = TestBed.inject(Router);
    store = TestBed.inject(RepositoryStore);
    await store.open('C:\\projects\\demo\\src');
  });

  it('gebruikt de titel van de route als die er is', async () => {
    await router.navigateByUrl('/dossiers');

    expect(document.title).toBe('Dossiers — Git Client MX');
  });

  it('valt zonder routetitel terug op de actieve repository, ook na een pagina met een eigen titel', async () => {
    await router.navigateByUrl('/dossiers');
    await router.navigateByUrl('/changes');

    expect(document.title).toBe('demo — Git Client MX');
  });
});
