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
    expect(button(main, 'Wisselen').disabled).toBe(true);
    expect(row(root, 'feature').querySelector('.row__tracking')?.textContent?.trim()).toBe('geen upstream');
    expect(root.textContent).toContain('v1.0');
  });

  it('vraagt bij een ongemergde branch nog een keer voordat hij geforceerd verwijdert', async () => {
    backend.deleteBranch.mockRejectedValueOnce(new AppError('not_merged', ''));
    const root = await render();

    button(row(root, 'feature'), 'Verwijderen').click();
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

    expect(button(row(root, 'main'), 'Mergen').disabled).toBe(true);
    button(row(root, 'feature'), 'Mergen').click();
    await vi.waitFor(() => expect(dialog()?.textContent).toContain('feature mergen in main?'));
    dialog()?.querySelector<HTMLInputElement>('input[type="checkbox"]')?.click();
    button(dialog() ?? document, 'Mergen').click();

    await vi.waitFor(() => expect(backend.merge).toHaveBeenCalledWith(ROOT, 'feature', true));
    await vi.waitFor(() => expect(navigate).toHaveBeenCalledWith('/changes'));
  });

  it('rebaset na bevestiging, met een waarschuwing over de upstream', async () => {
    const root = await render();

    button(row(root, 'feature'), 'Rebasen').click();
    await vi.waitFor(() => expect(dialog()?.textContent).toContain('main rebasen op feature?'));
    expect(dialog()?.textContent).toContain('force push');
    button(dialog() ?? document, 'Rebasen').click();

    await vi.waitFor(() => expect(backend.rebase).toHaveBeenCalledWith(ROOT, 'feature'));
  });

  it('checkt een remote branch uit', async () => {
    const root = await render();

    button(row(root, 'main').parentElement?.parentElement?.nextElementSibling ?? root, 'Uitchecken').click();

    await vi.waitFor(() => expect(backend.checkoutRemote).toHaveBeenCalledWith(ROOT, 'origin/main'));
  });
});
