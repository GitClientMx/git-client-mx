import { Clipboard } from '@angular/cdk/clipboard';
import { TestBed } from '@angular/core/testing';
import { Router } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { MergeOutlookKind } from '../../core/wails/backend';
import { branchList, createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { signature } from '../../testing/fake-signing';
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

    root.querySelector<HTMLButtonElement>(`button[aria-label="Actions for ${ref}"]`)?.click();

    return vi.waitFor(() => {
      const menu = document.querySelector<HTMLElement>('.menu');

      expect(menu).not.toBeNull();

      return menu as HTMLElement;
    });
  }

  /** Een item op zijn label: de eerste span, naast het icoon en boven een eventuele uitleg. */
  function item(menu: HTMLElement, label: string): HTMLButtonElement {

    const found = Array.from(menu.querySelectorAll<HTMLButtonElement>('.menu__item')).find((b) => (b.querySelector(':scope > span') ?? b).textContent?.trim() === label);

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
    expect(row(root, 'feature').querySelector('.row__tracking')?.textContent?.trim()).toBe('no upstream');
    expect(root.textContent).toContain('v1.0');
  });

  it('kan in het menu van de huidige branch niet wisselen, mergen of verwijderen', async () => {
    const root = await render();
    const menu = await openMenu(root, 'main');

    expect(item(menu, 'Switch').disabled).toBe(true);
    expect(item(menu, 'Merge into main…').disabled).toBe(true);
    expect(item(menu, 'Delete…').disabled).toBe(true);
    expect(item(menu, 'Rename…').disabled).toBe(false);
  });

  it('opent hetzelfde menu met een rechtsklik op de rij', async () => {
    const root = await render();

    row(root, 'feature').dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: 10, clientY: 10 }));
    const menu = await vi.waitFor(() => {
      const found = document.querySelector<HTMLElement>('.menu');

      expect(found).not.toBeNull();

      return found as HTMLElement;
    });
    item(menu, 'Switch').click();

    await vi.waitFor(() => expect(backend.switchBranch).toHaveBeenCalledWith(ROOT, 'feature'));
  });

  it('vraagt bij een ongemergde branch nog een keer voordat hij geforceerd verwijdert', async () => {
    backend.deleteBranch.mockRejectedValueOnce(new AppError('not_merged', ''));
    const root = await render();

    item(await openMenu(root, 'feature'), 'Delete…').click();
    // De container bestaat al voordat de inhoud erin staat.
    await vi.waitFor(() => expect(dialog()?.textContent).toContain('Delete feature?'));
    button(dialog() ?? document, 'Delete').click();

    await vi.waitFor(() => expect(backend.deleteBranch).toHaveBeenCalledWith(ROOT, 'feature', false));
    await vi.waitFor(() => expect(dialog()?.textContent).toContain("commits that aren't anywhere else"));
    button(dialog() ?? document, 'Delete anyway').click();

    await vi.waitFor(() => expect(backend.deleteBranch).toHaveBeenLastCalledWith(ROOT, 'feature', true));
  });

  it('maakt een nieuwe branch en wisselt er direct naartoe', async () => {
    const root = await render();

    button(root, 'New branch').click();
    await vi.waitFor(() => expect(document.querySelector('#prompt-input')).not.toBeNull());

    const input = document.querySelector<HTMLInputElement>('#prompt-input');

    if (input !== null) {
      input.value = 'feature/nieuw';
      input.dispatchEvent(new Event('input'));
    }

    await vi.waitFor(() => expect(button(document.body, 'Create').disabled).toBe(false));
    button(document.body, 'Create').click();

    await vi.waitFor(() => expect(backend.createBranch).toHaveBeenCalledWith(ROOT, 'feature/nieuw', '', true));
  });

  it('merget met --no-ff en gaat bij conflicten naar Wijzigingen', async () => {
    backend.merge.mockRejectedValueOnce(new AppError('conflict', ''));
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigateByUrl').mockResolvedValue(true);
    const root = await render();

    item(await openMenu(root, 'feature'), 'Merge into main…').click();
    await vi.waitFor(() => expect(dialog()?.textContent).toContain('Merge feature into main?'));
    dialog()?.querySelector<HTMLInputElement>('input[type="checkbox"]')?.click();
    button(dialog() ?? document, 'Merge').click();

    await vi.waitFor(() => expect(backend.merge).toHaveBeenCalledWith(ROOT, 'feature', true));
    await vi.waitFor(() => expect(navigate).toHaveBeenCalledWith('/changes'));
  });

  it('toont in de merge-dialoog vooraf waar het botst', async () => {
    backend.predictMerge.mockResolvedValueOnce({ kind: MergeOutlookKind.MergeConflicts, files: ['src/a.ts', 'src/b.ts'] });
    const root = await render();

    item(await openMenu(root, 'feature'), 'Merge into main…').click();
    await vi.waitFor(() => expect(dialog()?.textContent).toContain('will conflict in 2 files'));

    expect(backend.predictMerge).toHaveBeenCalledWith(ROOT, 'feature');
    expect(Array.from(dialog()?.querySelectorAll('.merge__files li') ?? []).map((li) => li.textContent)).toEqual(['src/a.ts', 'src/b.ts']);
  });

  it('merget ook als de voorspelling niet lukte', async () => {
    backend.predictMerge.mockRejectedValueOnce(new AppError('git_failed', ''));
    const root = await render();

    item(await openMenu(root, 'feature'), 'Merge into main…').click();
    await vi.waitFor(() => expect(dialog()?.textContent).toContain('Merge feature into main?'));

    expect(dialog()?.querySelector('.merge__outlook')).toBeNull();
    button(dialog() ?? document, 'Merge').click();
    await vi.waitFor(() => expect(backend.merge).toHaveBeenCalledWith(ROOT, 'feature', false));
  });

  it('rebaset na bevestiging, met een waarschuwing over de upstream', async () => {
    const root = await render();

    item(await openMenu(root, 'feature'), 'Rebase main onto this…').click();
    await vi.waitFor(() => expect(dialog()?.textContent).toContain('Rebase main onto feature?'));
    expect(dialog()?.textContent).toContain('force push');
    button(dialog() ?? document, 'Rebase').click();

    await vi.waitFor(() => expect(backend.rebase).toHaveBeenCalledWith(ROOT, 'feature'));
  });

  it('checkt een remote branch uit', async () => {
    const root = await render();

    item(await openMenu(root, 'origin/main'), 'Check out').click();

    await vi.waitFor(() => expect(backend.checkoutRemote).toHaveBeenCalledWith(ROOT, 'origin/main'));
  });

  it('kopieert de volledige naam, met de remote ervoor', async () => {
    const copy = vi.spyOn(TestBed.inject(Clipboard), 'copy').mockReturnValue(true);
    const root = await render();

    item(await openMenu(root, 'origin/main'), 'Copy name').click();

    expect(copy).toHaveBeenCalledWith('origin/main');
  });

  it('vergelijkt met de huidige branch, de huidige met zijn upstream, en een tag met de tag ervoor', async () => {
    const release = { commit: 'b'.repeat(40), subject: 'Release', annotated: false, signed: '' };

    backend.branches.mockResolvedValue({
      ...branchList(),
      tags: [
        { ...release, name: 'v0.9', commitTime: new Date('2026-10-01T12:00:00Z') },
        { ...release, name: 'v1.0', commitTime: new Date('2026-11-13T12:00:00Z') },
      ],
    });

    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    const root = await render();
    const compared = async (ref: string): Promise<unknown> => {
      item(await openMenu(root, ref), 'Compare with…').click();

      return navigate.mock.lastCall?.[1]?.queryParams;
    };

    expect(await compared('feature')).toEqual({ a: 'main', b: 'feature', diff: null });
    expect(await compared('main')).toEqual({ a: 'origin/main', b: 'main', diff: null });
    expect(await compared('origin/main')).toEqual({ a: 'main', b: 'origin/main', diff: null });
    expect(await compared('v1.0')).toEqual({ a: 'v0.9', b: 'v1.0', diff: null });
    // De oudste tag heeft geen tag ervoor: dan de huidige branch.
    expect(await compared('v0.9')).toEqual({ a: 'main', b: 'v0.9', diff: null });
    expect(navigate.mock.lastCall?.[0]).toEqual(['/compare']);
  });

  it('ondertekent een tag achteraf, met het bericht van de tag als voorstel, en alleen als hij nog niet ondertekend is', async () => {
    const release = { commit: 'b'.repeat(40), commitTime: new Date('2026-11-13T12:00:00Z') };

    backend.branches.mockResolvedValue({
      ...branchList(),
      tags: [
        { ...release, name: 'v0.9', subject: 'Release', annotated: false, signed: '' },
        { ...release, name: 'v1.0', subject: 'Release 1.0', annotated: true, signed: '' },
        { ...release, name: 'v1.1', subject: 'Release 1.1', annotated: true, signed: 'ssh' },
      ],
    });

    const root = await render();

    // Een ondertekende tag heeft het niet nodig.
    const signed = await openMenu(root, 'v1.1');

    expect(Array.from(signed.querySelectorAll('.menu__item')).some((b) => b.textContent?.includes('Sign tag…'))).toBe(false);
    document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = ''));

    // Een lichte tag krijgt zijn naam als bericht, een geannoteerde zijn eigen bericht.
    item(await openMenu(root, 'v0.9'), 'Sign tag…').click();

    const input = await vi.waitFor(() => {
      const element = document.querySelector<HTMLInputElement>('#prompt-input');

      expect(element).not.toBeNull();

      return element as HTMLInputElement;
    });

    expect(input.value).toBe('v0.9');
    button(document.querySelector('.prompt') as HTMLElement, 'Cancel').click();
    await vi.waitFor(() => expect(document.querySelector('.prompt')).toBeNull());
    expect(backend.signTag).not.toHaveBeenCalled();

    item(await openMenu(root, 'v1.0'), 'Sign tag…').click();

    const again = await vi.waitFor(() => {
      const element = document.querySelector<HTMLInputElement>('#prompt-input');

      expect(element).not.toBeNull();

      return element as HTMLInputElement;
    });

    expect(again.value).toBe('Release 1.0');
    button(document.querySelector('.prompt') as HTMLElement, 'Sign').click();
    await vi.waitFor(() => expect(backend.signTag).toHaveBeenCalledWith(expect.any(String), 'v1.0', 'Release 1.0'));
  });

  it('toont een schildje bij een ondertekende tag, met wat de controle zei', async () => {
    const release = { commit: 'b'.repeat(40), subject: 'Release', commitTime: new Date('2026-11-13T12:00:00Z'), annotated: true };

    backend.branches.mockResolvedValue({
      ...branchList(),
      tags: [
        { ...release, name: 'v0.9', annotated: false, signed: '' },
        { ...release, name: 'v1.0', signed: 'ssh' },
        { ...release, name: 'v1.1', signed: 'ssh' },
      ],
    });
    backend.tagSignatures.mockResolvedValue({ 'v1.0': signature() });

    const root = await render();

    expect(row(root, 'v0.9').querySelector('.row__signature')).toBeNull();

    // Geverifieerd: met wie. De controle van v1.1 gaf niets: dan staat er een neutraal schildje.
    await vi.waitFor(() => expect(row(root, 'v1.0').querySelector('app-signature-mark')?.getAttribute('title')).toBe('Signed and verified by jan@example.invalid'));

    expect(row(root, 'v1.1').querySelector('app-signature-mark')).toBeNull();
    expect(row(root, 'v1.1').querySelector('app-icon.row__signature')?.getAttribute('title')).toBe('Signed, not checked yet');
  });
});
