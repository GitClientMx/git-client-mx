import { Dialog } from '@angular/cdk/dialog';
import { TestBed } from '@angular/core/testing';

import { UpdateStore } from '../../core/state/update-store';
import { createFakeBackend, FakeBackend, provideFakeBackend, updateRelease, updateStatus } from '../../testing/fake-backend';
import { openUpdateDialog } from './update-dialog';
import { UpdateSettings } from './update-settings';
import { allowHeavySpec } from '../../testing/heavy-spec';

// Zwaar: de eerste test laadt lazy chunks en rendert veel in jsdom; zie testing/heavy-spec.ts.
allowHeavySpec();

describe('Updates in de app', () => {
  let backend: FakeBackend;
  let store: UpdateStore;

  beforeEach(async () => {
    backend = createFakeBackend();
    backend.checkForUpdate.mockResolvedValue(updateRelease());
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    store = TestBed.inject(UpdateStore);
    await store.loadStatus();
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  function button(text: string, scope: ParentNode = document): HTMLButtonElement | undefined {

    return [...scope.querySelectorAll('button')].find((b) => b.textContent?.trim() === text);
  }

  it('toont de release en werkt bij', async () => {
    await store.check();
    openUpdateDialog(TestBed.inject(Dialog));

    const dialog = await vi.waitFor(() => {
      const found = document.querySelector<HTMLElement>('.update');

      expect(found).not.toBeNull();

      return found as HTMLElement;
    });

    expect(dialog.querySelector('h2')?.textContent).toContain('Version 0.2.0 is available');
    expect(dialog.textContent).toContain('You have 0.1.0.');
    expect(dialog.querySelector('app-markdown')?.textContent).toContain('Sneller openen');

    button('View release', dialog)?.click();
    expect(backend.openUrl).toHaveBeenCalledWith(updateRelease().url);

    button('Update', dialog)?.click();
    await vi.waitFor(() => expect(backend.installUpdate).toHaveBeenCalled());
  });

  it('Later klikt de versie weg', async () => {
    await store.check();
    openUpdateDialog(TestBed.inject(Dialog));

    await vi.waitFor(() => expect(button('Later')).toBeDefined());
    button('Later')?.click();

    await vi.waitFor(() => expect(document.querySelector('.update')).toBeNull());
    expect(store.offer()).toBeNull();
  });

  it('laat bij Instellingen zoeken en vanzelf zoeken uitzetten', async () => {
    const fixture = TestBed.createComponent(UpdateSettings);
    const root = fixture.nativeElement as HTMLElement;

    await fixture.whenStable();
    expect(root.textContent).toContain('You have version 0.1.0.');

    button('Check now', root)?.click();
    await vi.waitFor(() => expect(root.textContent).toContain('Version 0.2.0 is available.'));

    root.querySelector<HTMLInputElement>('input[type="checkbox"]')?.click();
    await vi.waitFor(() => expect(backend.setAutomaticUpdates).toHaveBeenCalledWith(false));
  });

  it('zegt het als deze build niet naar updates zoekt', async () => {
    backend.updateStatus.mockResolvedValue(updateStatus({ supported: false }));
    await store.loadStatus();

    const fixture = TestBed.createComponent(UpdateSettings);

    await fixture.whenStable();
    expect((fixture.nativeElement as HTMLElement).textContent).toContain('This build does not check for updates.');
    expect(button('Check now', fixture.nativeElement as HTMLElement)).toBeUndefined();
  });
});
