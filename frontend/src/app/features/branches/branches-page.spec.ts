import { Clipboard } from '@angular/cdk/clipboard';
import { TestBed } from '@angular/core/testing';
import { Router } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { BranchesPage } from './branches-page';

const ROOT = REPOSITORY.root;

describe('BranchesPage', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(ROOT);

    const fixture = TestBed.createComponent(BranchesPage);
    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.querySelectorAll('.row__name').length).toBeGreaterThan(0));

    return root;
  }

  function row(root: HTMLElement, name: string): HTMLElement {

    const found = Array.from(root.querySelectorAll<HTMLElement>('.row')).find((r) => r.querySelector('.row__name')?.textContent?.trim() === name);

    if (found === undefined) {
      throw new Error(`geen rij ${name}`);
    }

    return found;
  }

  /** De open dialoog; de pagina zelf hangt ook in het document, met knoppen van dezelfde naam. */
  function dialog(): HTMLElement | null {

    return document.querySelector<HTMLElement>('.cdk-dialog-container');
  }

  /** Opent het menu van een rij met de knop rechts (Acties voor …). */
  async function openMenu(root: HTMLElement, ref: string): Promise<HTMLElement> {

    root.querySelector<HTMLButtonElement>(`button[aria-label="Acties voor ${ref}"]`)?.click();

    return vi.waitFor(() => {
      const menu = document.querySelector<HTMLElement>('.menu');

      expect(menu).not.toBeNull();

      return menu as HTMLElement;
    });
  }

  /** Een item op zijn label; bij een item met een uitleg eronder is dat het eerste stuk tekst. */
  function item(menu: HTMLElement, label: string): HTMLButtonElement {

    const found = Array.from(menu.querySelectorAll<HTMLButtonElement>('.menu__item')).find((b) => (b.firstElementChild ?? b).textContent?.trim() === label);

    if (found === undefined) {
      throw new Error(`geen menu-item ${label}`);
    }

    return found;
  }

  function button(scope: ParentNode, label: string): HTMLButtonElement {

    const found = Array.from(scope.querySelectorAll('button')).find((b) => b.textContent?.trim() === label);

    if (found === undefined) {
      throw new Error(`geen knop ${label}`);
    }

    return found;
  }

  it('toont lokaal met upstream, remote per remote en tags', async () => {
    const root = await render();
    const main = row(root, 'main');

    expect(main.classList).toContain('row--current');
    expect(main.querySelector('.row__tracking')?.textContent?.trim()).toBe('origin/main ↑1 ↓2');
    expect(row(root, 'feature').querySelector('.row__tracking')?.textContent?.trim()).toBe('geen upstream');
    expect(root.textContent).toContain('v1.0');
  });

  it('kan in het menu van de huidige branch niet wisselen, mergen of verwijderen', async () => {
    const root = await render();
    const menu = await openMenu(root, 'main');

    expect(item(menu, 'Wisselen').disabled).toBe(true);
    expect(item(menu, 'Mergen in main…').disabled).toBe(true);
    expect(item(menu, 'Verwijderen…').disabled).toBe(true);
    expect(item(menu, 'Hernoemen…').disabled).toBe(false);
  });

  it('opent hetzelfde menu met een rechtsklik op de rij', async () => {
    const root = await render();

    row(root, 'feature').dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: 10, clientY: 10 }));
    const menu = await vi.waitFor(() => {
      const found = document.querySelector<HTMLElement>('.menu');

      expect(found).not.toBeNull();

      return found as HTMLElement;
    });
    item(menu, 'Wisselen').click();

    await vi.waitFor(() => expect(backend.switchBranch).toHaveBeenCalledWith(ROOT, 'feature'));
  });

  it('vraagt bij een ongemergde branch nog een keer voordat hij geforceerd verwijdert', async () => {
    backend.deleteBranch.mockRejectedValueOnce(new AppError('not_merged', ''));
    const root = await render();

    item(await openMenu(root, 'feature'), 'Verwijderen…').click();
    // De container bestaat al voordat de inhoud erin staat.
    await vi.waitFor(() => expect(dialog()?.textContent).toContain('feature verwijderen?'));
    button(dialog() ?? document, 'Verwijderen').click();

    await vi.waitFor(() => expect(backend.deleteBranch).toHaveBeenCalledWith(ROOT, 'feature', false));
    await vi.waitFor(() => expect(dialog()?.textContent).toContain('commits die nergens anders staan'));
    button(dialog() ?? document, 'Toch verwijderen').click();

    await vi.waitFor(() => expect(backend.deleteBranch).toHaveBeenLastCalledWith(ROOT, 'feature', true));
  });

  it('maakt een nieuwe branch en wisselt er direct naartoe', async () => {
    const root = await render();

    button(root, 'Nieuwe branch').click();
    await vi.waitFor(() => expect(document.querySelector('#prompt-input')).not.toBeNull());

    const input = document.querySelector<HTMLInputElement>('#prompt-input');

    if (input !== null) {
      input.value = 'feature/nieuw';
      input.dispatchEvent(new Event('input'));
    }

    await vi.waitFor(() => expect(button(document.body, 'Aanmaken').disabled).toBe(false));
    button(document.body, 'Aanmaken').click();

    await vi.waitFor(() => expect(backend.createBranch).toHaveBeenCalledWith(ROOT, 'feature/nieuw', '', true));
  });

  it('merget met --no-ff en gaat bij conflicten naar Wijzigingen', async () => {
    backend.merge.mockRejectedValueOnce(new AppError('conflict', ''));
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigateByUrl').mockResolvedValue(true);
    const root = await render();

    item(await openMenu(root, 'feature'), 'Mergen in main…').click();
    await vi.waitFor(() => expect(dialog()?.textContent).toContain('feature mergen in main?'));
    dialog()?.querySelector<HTMLInputElement>('input[type="checkbox"]')?.click();
    button(dialog() ?? document, 'Mergen').click();

    await vi.waitFor(() => expect(backend.merge).toHaveBeenCalledWith(ROOT, 'feature', true));
    await vi.waitFor(() => expect(navigate).toHaveBeenCalledWith('/changes'));
  });

  it('rebaset na bevestiging, met een waarschuwing over de upstream', async () => {
    const root = await render();

    item(await openMenu(root, 'feature'), 'main hierop rebasen…').click();
    await vi.waitFor(() => expect(dialog()?.textContent).toContain('main rebasen op feature?'));
    expect(dialog()?.textContent).toContain('force push');
    button(dialog() ?? document, 'Rebasen').click();

    await vi.waitFor(() => expect(backend.rebase).toHaveBeenCalledWith(ROOT, 'feature'));
  });

  it('checkt een remote branch uit', async () => {
    const root = await render();

    item(await openMenu(root, 'origin/main'), 'Uitchecken').click();

    await vi.waitFor(() => expect(backend.checkoutRemote).toHaveBeenCalledWith(ROOT, 'origin/main'));
  });

  it('kopieert de volledige naam, met de remote ervoor', async () => {
    const copy = vi.spyOn(TestBed.inject(Clipboard), 'copy').mockReturnValue(true);
    const root = await render();

    item(await openMenu(root, 'origin/main'), 'Naam kopiëren').click();

    expect(copy).toHaveBeenCalledWith('origin/main');
  });
});
