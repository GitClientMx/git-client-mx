import { Location } from '@angular/common';
import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Route, Router, provideRouter } from '@angular/router';

import { routes } from '../../app.routes';
import { createFakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { RepositoryStore } from './repository-store';

const OTHER = 'C:\\projects\\ander';

@Component({ template: '' })
class Empty {}

/** De echte routes van de app, met een lege weergave erachter: het gaat om wat er op de route staat. */
function route(path: string): Route {

  return { ...routes.find((each) => each.path === path), component: Empty, loadComponent: undefined };
}

describe('Terug na een wissel van repository', () => {
  let router: Router;
  let location: Location;
  let store: RepositoryStore;

  beforeEach(async () => {
    const backend = createFakeBackend();

    backend.openRepository.mockImplementation((path) => Promise.resolve({ ...REPOSITORY, root: path }));
    TestBed.configureTestingModule({
      providers: [provideRouter([route('browse'), route('blame'), route('compare'), { path: 'history', component: Empty }]), provideFakeBackend(backend)],
    });
    router = TestBed.inject(Router);
    location = TestBed.inject(Location);
    store = TestBed.inject(RepositoryStore);
    router.setUpLocationChangeListener();
    await store.open(REPOSITORY.root);
  });

  async function back(url: string): Promise<void> {

    location.back();
    await vi.waitFor(() => expect(router.url).toBe(url));
  }

  it.each(['browse?path=a.txt', 'blame?path=a.txt', 'compare?a=main&b=feature'])('opent %s van de vorige repository zonder keuze', async (entry) => {
    await router.navigateByUrl(`/${entry}`);
    await router.navigateByUrl('/history');
    await store.open(OTHER);

    await back(`/${entry.split('?')[0]}`);
  });

  it('wist ook een stap terug op dezelfde weergave', async () => {
    await router.navigateByUrl('/blame?path=a.txt');
    await router.navigateByUrl('/blame?path=b.txt');
    await store.open(OTHER);
    await router.navigateByUrl('/blame?path=c.txt');

    await back('/blame');
  });

  it('laat een stap van de actieve repository staan', async () => {
    await router.navigateByUrl('/blame?path=a.txt');
    await router.navigateByUrl('/history');

    await back('/blame?path=a.txt');
  });
});
