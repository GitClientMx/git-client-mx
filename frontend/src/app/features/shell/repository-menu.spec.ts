import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { SystemStore } from '../../core/state/system-store';
import { RecentRepository } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { cloneSource, letterOf, looksLikeAddress, menuRecent, toneOf } from './repository-choices';
import { RepositoryMenu } from './repository-menu';

function recent(path: string, exists = true): RecentRepository {

  return { name: path.split('/').pop() ?? path, path, exists, openedAt: new Date('2026-11-20T10:00:00Z') };
}

describe('menuRecent', () => {
  it('laat mappen weg die er niet meer zijn en de repository die al open is', () => {
    const list = [recent('/p/open'), recent('/p/weg', false), recent('/p/een'), recent('/p/twee')];

    expect(menuRecent(list, '/p/open').map((r) => r.path)).toEqual(['/p/een', '/p/twee']);
  });

  it('toont hooguit acht repositories, tenzij er getypt wordt', () => {
    const list = Array.from({ length: 12 }, (_, index) => recent(`/p/r${index}`));

    expect(menuRecent(list, undefined)).toHaveLength(8);
    expect(menuRecent(list, undefined, 'r1')).toHaveLength(3);
  });

  it('filtert op de naam en op de map', () => {
    const list = [recent('/projects/docker-client-mx'), recent('/private/notes'), recent('/projects/adblocker')];

    expect(menuRecent(list, undefined, 'DOCK').map((r) => r.name)).toEqual(['docker-client-mx']);
    expect(menuRecent(list, undefined, 'projects').map((r) => r.name)).toEqual(['docker-client-mx', 'adblocker']);
  });

  it('laat de volgorde zoals de store hem geeft', () => {
    expect(menuRecent([recent('/p/b'), recent('/p/a')], undefined).map((r) => r.path)).toEqual(['/p/b', '/p/a']);
  });
});

describe('looksLikeAddress', () => {
  it('herkent HTTPS, ssh:// en git@host:pad', () => {
    expect(looksLikeAddress('https://codeberg.org/MartijnSchimmel/TinkerMX')).toBe(true);
    expect(looksLikeAddress('ssh://git@server/repo.git')).toBe(true);
    expect(looksLikeAddress('git@github.com:owner/repo.git')).toBe(true);
    expect(looksLikeAddress('docker')).toBe(false);
    expect(looksLikeAddress('C:\\projects\\x')).toBe(false);
  });
});

describe('cloneSource', () => {
  it('noemt de nieuwe map en waar hij vandaan komt', () => {
    expect(cloneSource('https://codeberg.org/MartijnSchimmel/TinkerMX')).toEqual({ name: 'TinkerMX', from: 'codeberg.org/MartijnSchimmel' });
    expect(cloneSource('git@github.com:owner/repo.git')).toEqual({ name: 'repo', from: 'github.com/owner' });
  });
});

describe('de tegel', () => {
  it('heeft de eerste letter, en steeds dezelfde tint voor dezelfde naam', () => {
    expect(letterOf('git-client-mx')).toBe('G');
    expect(letterOf('.dotfiles')).toBe('D');
    expect(toneOf('git-client-mx')).toBe(toneOf('git-client-mx'));
    expect(toneOf('git-client-mx')).toBeGreaterThanOrEqual(0);
    expect(toneOf('git-client-mx')).toBeLessThan(5);
  });
});

describe('RepositoryMenu', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    backend.recentRepositories.mockResolvedValue([
      { path: 'C:\\projects\\ander', name: 'ander', openedAt: new Date('2026-11-13T12:00:00Z'), exists: true },
      { path: 'C:\\projects\\tweede', name: 'tweede', openedAt: new Date('2026-11-12T12:00:00Z'), exists: true },
    ]);
    TestBed.configureTestingModule({ providers: [provideRouter([{ path: '**', children: [] }]), provideFakeBackend(backend)] });
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  async function openPanel(): Promise<HTMLInputElement> {

    await TestBed.inject(SystemStore).load();

    const fixture = TestBed.createComponent(RepositoryMenu);

    await fixture.whenStable();
    (fixture.nativeElement as HTMLElement).querySelector<HTMLButtonElement>('.trigger')?.click();

    return vi.waitFor(() => {
      expect(document.querySelectorAll('[role="option"]')).toHaveLength(2);

      return document.querySelector<HTMLInputElement>('input[aria-label="Find a repository"]') as HTMLInputElement;
    });
  }

  it('filtert de recente repositories en opent de gekozen met Enter', async () => {
    const input = await openPanel();

    input.value = 'twee';
    input.dispatchEvent(new Event('input'));
    await vi.waitFor(() => expect(document.querySelectorAll('[role="option"]')).toHaveLength(1));
    input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));

    await vi.waitFor(() => expect(backend.openRepository).toHaveBeenCalledWith('C:\\projects\\tweede'));
  });

  it('sluit met één knop alle tabs, als er meer dan één open staat', async () => {
    backend.openRepository.mockImplementation((path: string) => Promise.resolve({ ...REPOSITORY, root: path, name: path.split('\\').pop() ?? path }));
    const repositories = TestBed.inject(RepositoryStore);

    await repositories.open('C:\\projects\\ander');
    await repositories.open('C:\\projects\\tweede');
    await TestBed.inject(SystemStore).load();

    const fixture = TestBed.createComponent(RepositoryMenu);

    await fixture.whenStable();
    (fixture.nativeElement as HTMLElement).querySelector<HTMLButtonElement>('.trigger')?.click();

    const closeAll = (): HTMLButtonElement | undefined =>
      [...document.querySelectorAll<HTMLButtonElement>('.foot button')].find((button) => button.textContent?.trim() === 'Close all 2 tabs');

    await vi.waitFor(() => expect(closeAll()).toBeDefined());
    closeAll()?.click();

    await vi.waitFor(() => expect(repositories.tabs()).toEqual([]));
    expect(backend.closeRepository).toHaveBeenCalledTimes(2);
  });

  it('maakt van een geplakt adres een regel om te klonen', async () => {
    const input = await openPanel();

    input.value = 'https://codeberg.org/MartijnSchimmel/TinkerMX';
    input.dispatchEvent(new Event('input'));

    await vi.waitFor(() => expect(document.querySelector('[role="option"]')?.getAttribute('aria-label')).toBe('Clone TinkerMX'));
    expect(document.querySelector('.what')?.textContent).toContain('opens the clone dialog with this address filled in');
  });
});
