import { Clipboard } from '@angular/cdk/clipboard';
import { TestBed } from '@angular/core/testing';
import { Router } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { UndoStore } from '../../core/state/undo-store';
import { AppError } from '../../core/wails/app-error';
import { MergeOutlookKind, UndoKind } from '../../core/wails/backend';
import { branchList, createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { signature } from '../../testing/fake-signing';
import { lastSuccessText, successToasts } from '../../testing/toasts';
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

    await vi.waitFor(() => expect(root.querySelectorAll('.row__label').length).toBeGreaterThan(0));

    return root;
  }

  /** De weergave Tags, met de tags in plaats van de branches. */
  async function showTags(root: HTMLElement): Promise<void> {

    button(root, 'Tags 1').click();
    await vi.waitFor(() => expect(root.querySelector('.head__title')?.textContent).toBe('Tags'));
  }

  function row(root: HTMLElement, name: string): HTMLElement {

    const found = Array.from(root.querySelectorAll<HTMLElement>('.row')).find((r) => r.querySelector('.row__label')?.textContent?.trim() === name);

    if (found === undefined) {
      throw new Error(`geen rij ${name}`);
    }

    return found;
  }

  /** De open dialoog; de pagina zelf hangt ook in het document, met knoppen van dezelfde naam. */
  function dialog(): HTMLElement | null {

    return document.querySelector<HTMLElement>('.cdk-dialog-container');
  }

  /** Opent het menu ⋯ van een branch of tag: kies de rij, dan ⋯ in het dossier rechts. */
  async function openMenu(root: HTMLElement, ref: string): Promise<HTMLElement> {

    const more = (): HTMLButtonElement => root.querySelector<HTMLButtonElement>('.dossier__more') as HTMLButtonElement;

    // Een menu dat nog open staat eerst dicht: ⋯ is één knop voor elke gekozen branch.
    if (more()?.getAttribute('aria-expanded') === 'true') {
      more().click();
      await vi.waitFor(() => expect(document.querySelector('.menu')).toBeNull());
    }

    row(root, ref).querySelector<HTMLButtonElement>('.row__main')?.click();
    await vi.waitFor(() => expect(root.querySelector('.dossier__title')?.textContent).toBe(ref));
    more().click();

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

  /** Een branch die alleen op origin staat. */
  function withRemoteOnly(): void {

    const list = branchList();

    backend.branches.mockResolvedValue({ ...list, branches: [...list.branches, { ...list.branches[2], name: 'origin/elders', commit: 'f'.repeat(40), baseAhead: 1 }] });
  }

  function button(scope: ParentNode, label: string): HTMLButtonElement {

    const found = Array.from(scope.querySelectorAll('button')).find((b) => b.textContent?.replace(/\s+/g, ' ').trim() === label);

    if (found === undefined) {
      throw new Error(`geen knop ${label}`);
    }

    return found;
  }

  it('zegt bij een branch waarvan het werk al onder een andere hash in de huidige zit: already in main (same change)', async () => {
    const list = branchList();

    backend.branches.mockResolvedValue({ ...list, branches: list.branches.map((branch) => (branch.name === 'feature' ? { ...branch, sameChange: true } : branch)) });

    const root = await render();

    expect(row(root, 'feature').querySelector('.row__state')?.textContent?.trim()).toBe('already in main (same change)');
  });

  it('toont één regel per branch, in groepen naar wat hij is ten opzichte van de huidige', async () => {
    const root = await render();
    const chips = (name: string): string[] => [...row(root, name).querySelectorAll('.where')].map((chip) => chip.textContent?.trim() ?? '');

    // origin/main staat niet apart: hij hoort bij main.
    expect([...root.querySelectorAll('.row__label')].map((label) => label.textContent?.trim())).toEqual(['main', 'feature']);
    expect([...root.querySelectorAll('.group__title')].map((title) => title.textContent?.trim())).toEqual(['Current', 'In progress', 'Merged into main']);
    expect(chips('main')).toEqual(['● here', 'origin · 1 to push']);
    expect(chips('feature')).toEqual(['here']);
    expect(row(root, 'feature').querySelector('.row__state')?.textContent?.trim()).toBe('2 commits ahead');
    expect(root.querySelector('.head__summary')?.textContent).toBe('1 branch with work not in main · origin is 1 commit behind main');

    // Rechts de huidige branch: hoe ver de remote achter is, en pushen.
    expect(root.querySelector('.dossier__title')?.textContent).toBe('main');
    expect(root.querySelector('.dossier__sub')?.textContent).toBe('Checked out · 1 commit not on origin/main yet');
    expect(button(root, 'Push 1 to origin')).toBeDefined();
  });

  it('haalt een gemergede branch overal weg, na een vraag die zegt waar', async () => {
    const list = branchList();
    const merged = { ...list.branches[1], name: 'klaar', commit: 'e'.repeat(40), baseAhead: 0 };

    backend.branches.mockResolvedValue({ ...list, branches: [...list.branches, merged, { ...merged, name: 'origin/klaar', remote: true }] });
    const root = await render();

    row(root, 'klaar').querySelector<HTMLButtonElement>('.row__main')?.click();
    await vi.waitFor(() => expect(root.querySelector('.dossier__sub')?.textContent).toBe('Merged into main: everything in it is already in main'));
    button(root, 'Delete here and on origin…').click();
    await vi.waitFor(() => expect(dialog()?.textContent).toContain('Delete klaar here and on origin?'));
    button(dialog() ?? document, 'Delete').click();

    await vi.waitFor(() => expect(backend.deleteRemoteBranch).toHaveBeenCalledWith(ROOT, 'origin', 'klaar'));
    expect(backend.deleteBranch).toHaveBeenCalledWith(ROOT, 'klaar', false);
    await vi.waitFor(() => expect(lastSuccessText()).toContain('Deleted klaar here and on origin.'));
  });

  it('zegt het weghalen in het aanbod met Undo, niet in een tweede melding', async () => {
    const list = branchList();
    const merged = { ...list.branches[1], name: 'klaar', commit: 'e'.repeat(40), baseAhead: 0 };
    const undoItem = { id: 'd1', kind: UndoKind.UndoDeleteBranch, title: 'Deleted branch "klaar"', at: new Date(), blocked: '' };

    backend.branches.mockResolvedValue({ ...list, branches: [...list.branches, merged, { ...merged, name: 'origin/klaar', remote: true }] });
    // Na het weghalen kan de branch terug: dat is het item van deze actie.
    backend.undoList.mockImplementation(() => Promise.resolve(backend.deleteBranch.mock.calls.length > 0 ? [undoItem] : []));
    const root = await render();

    row(root, 'klaar').querySelector<HTMLButtonElement>('.row__main')?.click();
    await vi.waitFor(() => expect(button(root, 'Delete here and on origin…')).toBeDefined());
    button(root, 'Delete here and on origin…').click();
    await vi.waitFor(() => expect(dialog()?.textContent).toContain('Delete klaar here and on origin?'));
    button(dialog() ?? document, 'Delete').click();

    const undo = TestBed.inject(UndoStore);

    await vi.waitFor(() => expect(undo.offerText()).toBe('Deleted klaar here and on origin. Undo brings it back here only.'));
    expect(undo.offer()?.id).toBe('d1');
    expect(successToasts()).toHaveLength(0);
  });

  it('pusht de huidige branch ook naar een tweede remote', async () => {
    backend.branches.mockResolvedValue({ ...branchList(), remotes: ['origin', 'codeberg'] });
    const root = await render();

    const codeberg = [...root.querySelectorAll('.place')].find((place) => place.querySelector('.place__where')?.textContent === 'codeberg') as HTMLElement;

    expect(codeberg.querySelector('.place__state')?.textContent).toBe('not there');
    button(codeberg, 'Push here too').click();
    await vi.waitFor(() => expect(backend.pushTo).toHaveBeenCalledWith(ROOT, 'codeberg'));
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

    button(root, 'New branch…').click();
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
    dialog()?.querySelector<HTMLInputElement>('.merge__no-ff')?.click();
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

  it('squasht tot één commit met het voorgestelde, aan te passen bericht', async () => {
    backend.squashMessage.mockResolvedValueOnce('Squash merge feature');
    const root = await render();

    item(await openMenu(root, 'feature'), 'Merge into main…').click();
    await vi.waitFor(() => expect(dialog()?.textContent).toContain('Merge feature into main?'));
    dialog()?.querySelector<HTMLInputElement>('.merge__squash')?.click();
    await vi.waitFor(() => expect(dialog()?.querySelector('textarea')?.value).toBe('Squash merge feature'));
    expect(backend.squashMessage).toHaveBeenCalledWith(ROOT, 'feature', 'main');

    const message = dialog()?.querySelector('textarea');

    if (message) {
      message.value = 'Alles in een';
      message.dispatchEvent(new Event('input'));
    }

    button(dialog() ?? document, 'Squash and commit').click();

    await vi.waitFor(() => expect(backend.squashMerge).toHaveBeenCalledWith(ROOT, 'feature', 'Alles in een'));
    expect(backend.merge).not.toHaveBeenCalled();
  });

  it('biedt squashen niet aan als de merge zou conflicteren', async () => {
    backend.predictMerge.mockResolvedValueOnce({ kind: MergeOutlookKind.MergeConflicts, files: ['src/a.ts'] });
    const root = await render();

    item(await openMenu(root, 'feature'), 'Merge into main…').click();
    await vi.waitFor(() => expect(dialog()?.textContent).toContain('will conflict'));

    expect(dialog()?.querySelector<HTMLInputElement>('.merge__squash')?.disabled).toBe(true);
  });

  it('rebaset na bevestiging, met een waarschuwing over de upstream', async () => {
    const root = await render();

    item(await openMenu(root, 'feature'), 'Rebase main onto this…').click();
    await vi.waitFor(() => expect(dialog()?.textContent).toContain('Rebase main onto feature?'));
    expect(dialog()?.textContent).toContain('force push');
    button(dialog() ?? document, 'Rebase').click();

    await vi.waitFor(() => expect(backend.rebase).toHaveBeenCalledWith(ROOT, 'feature'));
  });

  it('checkt een branch uit die alleen op een remote staat', async () => {
    withRemoteOnly();
    const root = await render();

    item(await openMenu(root, 'elders'), 'Check out').click();

    await vi.waitFor(() => expect(backend.checkoutRemote).toHaveBeenCalledWith(ROOT, 'origin/elders'));
  });

  it('kopieert de volledige naam, met de remote ervoor', async () => {
    withRemoteOnly();
    const copy = vi.spyOn(TestBed.inject(Clipboard), 'copy').mockReturnValue(true);
    const root = await render();

    item(await openMenu(root, 'elders'), 'Copy name').click();

    expect(copy).toHaveBeenCalledWith('origin/elders');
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

    button(root, 'Tags 2').click();
    await vi.waitFor(() => expect(root.querySelector('.head__title')?.textContent).toBe('Tags'));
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

    button(root, 'Tags 3').click();
    await vi.waitFor(() => expect(root.querySelector('.head__title')?.textContent).toBe('Tags'));

    // Een ondertekende tag heeft het niet nodig.
    const signed = await openMenu(root, 'v1.1');

    expect(Array.from(signed.querySelectorAll('.menu__item')).some((b) => b.textContent?.includes('Sign tag…'))).toBe(false);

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

  it('pusht een tag naar een remote', async () => {
    const root = await render();

    await showTags(root);
    item(await openMenu(root, 'v1.0'), 'Push to origin').click();
    await vi.waitFor(() => expect(backend.pushTag).toHaveBeenCalledWith(ROOT, 'origin', 'v1.0'));
    await vi.waitFor(() => expect(lastSuccessText()?.trim()).toBe('Tag v1.0 is on origin.'));
  });

  it('verwijdert een tag op de remote pas na bevestiging, met wat daar staat', async () => {
    backend.remoteTag.mockResolvedValue({ object: 'e'.repeat(40), commit: 'f'.repeat(40), same: false });

    const root = await render();

    await showTags(root);
    item(await openMenu(root, 'v1.0'), 'Delete on origin…').click();
    await vi.waitFor(() => expect(dialog()?.textContent).toContain('differs from yours: it points to fffffff'));
    expect(backend.deleteRemoteTag).not.toHaveBeenCalled();

    button(dialog() as HTMLElement, 'Delete on remote').click();
    await vi.waitFor(() => expect(backend.deleteRemoteTag).toHaveBeenCalledWith(ROOT, 'origin', 'v1.0', 'e'.repeat(40)));
  });

  it('verwijdert een tag hier na bevestiging', async () => {
    const root = await render();

    await showTags(root);
    item(await openMenu(root, 'v1.0'), 'Delete here…').click();

    const confirmButton = await vi.waitFor(() => button(dialog() as HTMLElement, 'Delete'));

    expect(backend.deleteTag).not.toHaveBeenCalled();
    confirmButton.click();
    await vi.waitFor(() => expect(backend.deleteTag).toHaveBeenCalledWith(ROOT, 'v1.0'));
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

    button(root, 'Tags 3').click();
    await vi.waitFor(() => expect(root.querySelector('.head__title')?.textContent).toBe('Tags'));
    expect(row(root, 'v0.9').querySelector('.row__signature')).toBeNull();

    // Geverifieerd: met wie. De controle van v1.1 gaf niets: dan staat er een neutraal schildje.
    await vi.waitFor(() => expect(row(root, 'v1.0').querySelector('app-signature-mark')?.getAttribute('title')).toBe('Signed and verified by jan@example.invalid'));

    expect(row(root, 'v1.1').querySelector('app-signature-mark')).toBeNull();
    expect(row(root, 'v1.1').querySelector('app-icon.row__signature')?.getAttribute('title')).toBe('Signed, not checked yet');
  });

  it('toont bij Tags de laatste release bovenaan, met wat er sindsdien bij kwam', async () => {
    backend.browseInfo.mockResolvedValue({
      latest: false,
      branch: 'main',
      behind: 4,
      commit: { hash: 'b'.repeat(40), subject: 'Release', when: new Date('2026-11-13T12:00:00Z') },
      commits: [],
      total: 1,
      since: 0,
      added: 0,
      deleted: 0,
    });
    const root = await render();

    await showTags(root);
    await vi.waitFor(() => expect(root.querySelector('.release__hint')?.textContent).toBe('main has 4 commits since'));
    expect(root.querySelector('.release__title')?.textContent).toContain('Latest release v1.0');
    expect(root.querySelector('.dossier__title')?.textContent).toBe('v1.0');
    expect(backend.browseInfo).toHaveBeenCalledWith(ROOT, 'b'.repeat(40), '');
  });
});
