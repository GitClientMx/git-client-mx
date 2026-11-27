import { Dialog } from '@angular/cdk/dialog';
import { ApplicationRef } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { Remote } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { editRemotes } from './remotes-dialog';

const ORIGIN: Remote = { name: 'origin', url: 'https://codeberg.org/me/app.git', pushUrl: '' };
const UPSTREAM: Remote = { name: 'upstream', url: 'https://github.com/org/app.git', pushUrl: 'ssh://git@github.com/org/app.git' };

describe('RemotesDialog', () => {
  let backend: FakeBackend;

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  beforeEach(async () => {
    backend = createFakeBackend();
    backend.remotes.mockResolvedValue([ORIGIN, UPSTREAM]);
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
  });

  function type(input: HTMLInputElement, value: string): void {

    input.value = value;
    input.dispatchEvent(new Event('input'));
  }

  async function open(): Promise<HTMLElement> {

    void editRemotes(TestBed.inject(Dialog));

    return vi.waitFor(async () => {
      await TestBed.inject(ApplicationRef).whenStable();

      const found = document.querySelector<HTMLElement>('.remotes');

      expect(found?.querySelector('.remotes__row')).not.toBeNull();

      return found as HTMLElement;
    });
  }

  function button(scope: ParentNode, label: string): HTMLButtonElement {

    return [...scope.querySelectorAll<HTMLButtonElement>('button')].find((b) => (b.getAttribute('aria-label') ?? b.textContent?.trim()) === label) as HTMLButtonElement;
  }

  it('toont de remotes met hun adres, en het aparte push-adres', async () => {
    const dialog = await open();

    expect(backend.remotes).toHaveBeenCalledWith(REPOSITORY.root);
    expect([...dialog.querySelectorAll('.remotes__name')].map((name) => name.textContent)).toEqual(['origin', 'upstream']);
    expect(dialog.querySelector<HTMLInputElement>('input[aria-label="Address of upstream"]')?.value).toBe(UPSTREAM.url);
    expect(dialog.textContent).toContain('Pushes to ssh://git@github.com/org/app.git');
  });

  it('bewaart een gewijzigd adres, en laat Save address uit zolang er niets veranderd is', async () => {
    backend.setRemoteUrl.mockResolvedValue([{ ...ORIGIN, url: 'git@codeberg.org:me/app.git' }, UPSTREAM]);
    const dialog = await open();

    expect(button(dialog, 'Save address').disabled).toBe(true);

    type(dialog.querySelector<HTMLInputElement>('input[aria-label="Address of origin"]') as HTMLInputElement, ' git@codeberg.org:me/app.git ');
    await TestBed.inject(ApplicationRef).whenStable();
    button(dialog, 'Save address').click();

    await vi.waitFor(() => expect(backend.setRemoteUrl).toHaveBeenCalledWith(REPOSITORY.root, 'origin', 'git@codeberg.org:me/app.git'));
    await vi.waitFor(() => expect(dialog.querySelector<HTMLInputElement>('input[aria-label="Address of origin"]')?.value).toBe('git@codeberg.org:me/app.git'));
  });

  it('stelt upstream voor als origin er al is, en voegt een remote toe', async () => {
    backend.addRemote.mockResolvedValue([ORIGIN, UPSTREAM, { name: 'upstream2', url: 'https://example.com/x.git', pushUrl: '' }]);
    const dialog = await open();

    expect(dialog.querySelector<HTMLInputElement>('input[aria-label="Name of the new remote"]')?.placeholder).toBe('upstream');

    type(dialog.querySelector<HTMLInputElement>('input[aria-label="Address of the new remote"]') as HTMLInputElement, 'https://example.com/x.git');
    await TestBed.inject(ApplicationRef).whenStable();
    dialog.querySelector('form.remotes__add')?.dispatchEvent(new Event('submit', { cancelable: true }));

    await vi.waitFor(() => expect(backend.addRemote).toHaveBeenCalledWith(REPOSITORY.root, 'upstream', 'https://example.com/x.git'));
  });

  it('vraagt om bevestiging voor een remote verwijdert wordt', async () => {
    backend.removeRemote.mockResolvedValue([ORIGIN]);
    const dialog = await open();

    button(dialog, 'Remove upstream').click();

    await vi.waitFor(async () => {
      await TestBed.inject(ApplicationRef).whenStable();
      expect(document.querySelector('.cdk-dialog-container [role="alertdialog"], [role="alertdialog"]')).not.toBeNull();
    });
    expect(backend.removeRemote).not.toHaveBeenCalled();

    const confirmButton = [...document.querySelectorAll<HTMLButtonElement>('[role="alertdialog"] button, .cdk-dialog-container button')].find(
      (b) => b.textContent?.trim() === 'Remove',
    );
    confirmButton?.click();

    await vi.waitFor(() => expect(backend.removeRemote).toHaveBeenCalledWith(REPOSITORY.root, 'upstream'));
  });

  it('toont wat de backend weigert en laat de invoer staan', async () => {
    backend.addRemote.mockRejectedValue(new AppError('invalid_argument', 'the address must not contain a password or token'));
    const dialog = await open();

    type(dialog.querySelector<HTMLInputElement>('input[aria-label="Address of the new remote"]') as HTMLInputElement, 'https://me:secret@example.com/x.git');
    await TestBed.inject(ApplicationRef).whenStable();
    dialog.querySelector('form.remotes__add')?.dispatchEvent(new Event('submit', { cancelable: true }));

    await vi.waitFor(() => expect(dialog.querySelector('[role="alert"]')?.textContent).toContain('must not contain a password'));
    expect(dialog.querySelector<HTMLInputElement>('input[aria-label="Address of the new remote"]')?.value).toBe('https://me:secret@example.com/x.git');
  });

  it('biedt Publish to… aan zolang er geen remote is, en opent die dialoog', async () => {
    backend.remotes.mockResolvedValue([]);
    backend.publishHosts.mockResolvedValue([]);
    void editRemotes(TestBed.inject(Dialog));

    const publish = await vi.waitFor(async () => {
      await TestBed.inject(ApplicationRef).whenStable();

      const found = button(document, 'Publish to…');

      expect(found).toBeDefined();

      return found;
    });

    publish.click();

    await vi.waitFor(() => expect(document.querySelector('.publish')).not.toBeNull());
    expect(backend.publishHosts).toHaveBeenCalled();
  });

  it('biedt Publish to… niet aan als er al een remote is', async () => {
    const dialog = await open();

    expect(button(dialog, 'Publish to…')).toBeUndefined();
  });
});
