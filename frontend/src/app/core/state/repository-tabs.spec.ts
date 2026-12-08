import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';

import { RepositoryTabs } from '../../features/shell/repository-tabs';
import { createFakeBackend, FakeBackend, HEAD, provideFakeBackend } from '../../testing/fake-backend';
import { AppError } from '../wails/app-error';
import { Repository } from '../wails/backend';
import { RepositoryStore } from './repository-store';
import { ToastStore } from './toast-store';

function repository(name: string): Repository {

  return { root: `C:\\projects\\${name}`, name, head: HEAD, untrustedConfig: [] };
}

/** De laatste map van een Windows-pad. */
function nameOf(path: string): string {

  return path.split('\\').pop() ?? path;
}

describe('Repositories in tabs', () => {
  let backend: FakeBackend;
  let store: RepositoryStore;

  beforeEach(() => {
    localStorage.removeItem('open-repositories');
    backend = createFakeBackend();
    backend.openRepository.mockImplementation((path) => Promise.resolve(repository(nameOf(path))));
    TestBed.configureTestingModule({ providers: [provideRouter([{ path: '**', children: [] }]), provideFakeBackend(backend)] });
    store = TestBed.inject(RepositoryStore);
  });

  afterEach(() => localStorage.removeItem('open-repositories'));

  it('opent een tweede repository in een eigen tab, en wisselt', async () => {
    await store.open('C:\\projects\\een');
    await store.open('C:\\projects\\twee');

    expect(store.tabs().map((tab) => tab.name)).toEqual(['een', 'twee']);
    expect(store.repository()?.name).toBe('twee');
    expect(backend.closeRepository).not.toHaveBeenCalled();

    // Opnieuw openen maakt geen tweede tab, maar wisselt.
    await store.open('C:\\projects\\een');
    expect(store.tabs()).toHaveLength(2);
    expect(store.repository()?.name).toBe('een');
    expect(document.title).toBe('een — Git Client MX');

    await store.activateNext();
    expect(store.repository()?.name).toBe('twee');
  });

  it('sluit een tab en maakt die ernaast actief', async () => {
    await store.open('C:\\projects\\een');
    await store.open('C:\\projects\\twee');
    await store.open('C:\\projects\\drie');
    await store.activate('C:\\projects\\twee');

    await store.close();

    expect(backend.closeRepository).toHaveBeenCalledWith('C:\\projects\\twee');
    expect(store.tabs().map((tab) => tab.name)).toEqual(['een', 'drie']);
    expect(store.repository()?.name).toBe('drie');

    await store.close('C:\\projects\\een');
    expect(store.repository()?.name).toBe('drie');
  });

  it('zet de tabs van de vorige keer terug, zonder wat weg is', async () => {
    await store.open('C:\\projects\\een');
    await store.open('C:\\projects\\weg');
    await store.open('C:\\projects\\twee');
    await store.activate('C:\\projects\\een');

    // Een nieuwe app: dezelfde opslag, een verse store.
    TestBed.resetTestingModule();
    backend = createFakeBackend();
    backend.openRepository.mockImplementation((path) => (path.endsWith('weg') ? Promise.reject(new Error('weg')) : Promise.resolve(repository(nameOf(path)))));
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
    const fresh = TestBed.inject(RepositoryStore);

    expect(await fresh.restore()).toBe(true);
    expect(fresh.tabs().map((tab) => tab.name)).toEqual(['een', 'twee']);
    expect(fresh.repository()?.name).toBe('een');
  });

  it('vergeet een verwijderde map, en bewaart een onbereikbare', async () => {
    localStorage.setItem('open-repositories', JSON.stringify({ roots: ['C:\\projects\\een', 'C:\\projects\\weg', 'E:\\usb'], active: null }));
    backend.openRepository.mockImplementation((path) => {

      if (path.endsWith('een')) {
        return Promise.resolve(repository('een'));
      }

      return Promise.reject(new AppError(path.endsWith('weg') ? 'folder_removed' : 'not_found', path));
    });

    await store.restore();

    expect((JSON.parse(localStorage.getItem('open-repositories') ?? '') as { roots: string[] }).roots).toEqual(['C:\\projects\\een', 'E:\\usb']);
    expect(TestBed.inject(ToastStore).toasts()).toHaveLength(1);
  });

  it('toont de tabs pas vanaf twee, en sluit met het kruisje', async () => {
    const fixture = TestBed.createComponent(RepositoryTabs);
    const root = fixture.nativeElement as HTMLElement;
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigateByUrl');

    await store.open('C:\\projects\\een');
    await fixture.whenStable();
    expect(root.querySelector('[role="tablist"]')).toBeNull();

    await store.open('C:\\projects\\twee');
    await fixture.whenStable();
    expect([...root.querySelectorAll('[role="tab"]')].map((tab) => tab.textContent?.trim())).toEqual(['een', 'twee']);
    expect(root.querySelector('[role="tab"][aria-selected="true"]')?.textContent?.trim()).toBe('twee');

    root.querySelector<HTMLButtonElement>('[aria-label="Close twee"]')?.click();
    await vi.waitFor(() => expect(store.tabs()).toHaveLength(1));
    expect(store.repository()?.name).toBe('een');
    // Er is nog een repository open: niet naar het startscherm.
    expect(navigate).not.toHaveBeenCalledWith('/');
  });
});
