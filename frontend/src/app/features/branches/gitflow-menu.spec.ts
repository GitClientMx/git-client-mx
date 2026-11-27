import { TestBed } from '@angular/core/testing';
import { Router } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { branchList, createFakeBackend, FakeBackend, gitFlowSettings, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { BranchesPage } from './branches-page';

const ROOT = REPOSITORY.root;

describe('Git flow in het menu van een branch', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    const list = branchList();
    const feature = list.branches[1];

    backend.branches.mockResolvedValue({
      ...list,
      branches: [...list.branches, { ...feature, name: 'feature/login' }, { ...feature, name: 'release/1.0', commit: 'e'.repeat(40) }],
    });
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(ROOT);

    const fixture = TestBed.createComponent(BranchesPage);
    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.querySelectorAll('.row__label').length).toBeGreaterThan(0));
    await vi.waitFor(() => expect(backend.gitFlowConfig).toHaveBeenCalled());

    return root;
  }

  async function openMenu(root: HTMLElement, ref: string): Promise<HTMLElement> {

    const more = (): HTMLButtonElement => root.querySelector<HTMLButtonElement>('.dossier__more') as HTMLButtonElement;

    if (more()?.getAttribute('aria-expanded') === 'true') {
      more().click();
      await vi.waitFor(() => expect(document.querySelector('.menu')).toBeNull());
    }

    const rows = Array.from(root.querySelectorAll<HTMLElement>('.row'));

    rows.find((r) => r.querySelector('.row__label')?.textContent?.trim() === ref)?.querySelector<HTMLButtonElement>('.row__main')?.click();
    await vi.waitFor(() => expect(root.querySelector('.dossier__title')?.textContent).toBe(ref));
    more().click();

    return vi.waitFor(() => {
      const menu = document.querySelector<HTMLElement>('.menu');

      expect(menu).not.toBeNull();

      return menu as HTMLElement;
    });
  }

  function labels(menu: HTMLElement): string[] {

    return Array.from(menu.querySelectorAll('.menu__item')).map((b) => (b.querySelector(':scope > span') ?? b).textContent?.trim() ?? '');
  }

  function item(menu: HTMLElement, label: string): HTMLButtonElement {

    const found = Array.from(menu.querySelectorAll<HTMLButtonElement>('.menu__item')).find((b) => (b.querySelector(':scope > span') ?? b).textContent?.trim() === label);

    if (found === undefined) {
      throw new Error(`geen menu-item ${label}`);
    }

    return found;
  }

  function dialog(): HTMLElement | null {

    return document.querySelector<HTMLElement>('.cdk-dialog-container');
  }

  function dialogButton(label: string): HTMLButtonElement {

    const found = Array.from(dialog()?.querySelectorAll('button') ?? []).find((b) => b.textContent?.trim() === label);

    if (found === undefined) {
      throw new Error(`geen knop ${label}`);
    }

    return found;
  }

  it('toont Start feature, release en hotfix, en Finish alleen op een git-flow-branch', async () => {
    const root = await render();
    const main = labels(await openMenu(root, 'main'));

    expect(main).toEqual(expect.arrayContaining(['Start feature…', 'Start release…', 'Start hotfix…']));
    expect(main.some((label) => label.startsWith('Finish'))).toBe(false);
    expect(labels(await openMenu(root, 'feature/login'))).toContain('Finish feature login…');
    expect(labels(await openMenu(root, 'release/1.0'))).toContain('Finish release 1.0…');
  });

  it('vraagt een naam, zegt waarvandaan de branch komt, en start pas na de bevestiging', async () => {
    const root = await render();

    item(await openMenu(root, 'main'), 'Start feature…').click();
    await vi.waitFor(() => expect(document.querySelector('#prompt-input')).not.toBeNull());

    const input = document.querySelector<HTMLInputElement>('#prompt-input') as HTMLInputElement;

    input.value = 'payment';
    input.dispatchEvent(new Event('input'));
    await vi.waitFor(() => expect(dialogButton('Continue').disabled).toBe(false));
    dialogButton('Continue').click();

    await vi.waitFor(() => expect(dialog()?.textContent).toContain('Creates feature/payment from develop and switches to it.'));
    expect(backend.gitFlowStart).not.toHaveBeenCalled();
    dialogButton('Start feature').click();

    await vi.waitFor(() => expect(backend.gitFlowStart).toHaveBeenCalledWith(ROOT, 'feature', 'payment'));
  });

  it('noemt bij Finish van een release de merges en de tag, en ruimt op tenzij het vinkje uit staat', async () => {
    const root = await render();

    item(await openMenu(root, 'release/1.0'), 'Finish release 1.0…').click();
    await vi.waitFor(() => expect(dialog()?.textContent).toContain('Tags main as v1.0'));
    expect(dialog()?.textContent).toContain('Merges v1.0 back into develop');
    dialog()?.querySelector<HTMLInputElement>('input[type="checkbox"]')?.click();
    dialogButton('Finish').click();

    await vi.waitFor(() => expect(backend.gitFlowFinish).toHaveBeenCalledWith(ROOT, 'release/1.0', false));
  });

  it('ruimt standaard op na Finish van een feature', async () => {
    const root = await render();

    item(await openMenu(root, 'feature/login'), 'Finish feature login…').click();
    await vi.waitFor(() => expect(dialog()?.textContent).toContain('Merges feature/login into develop'));
    dialogButton('Finish').click();

    await vi.waitFor(() => expect(backend.gitFlowFinish).toHaveBeenCalledWith(ROOT, 'feature/login', true));
  });

  it('zegt bij een conflict wat al klaar is en brengt de gebruiker naar Wijzigingen', async () => {
    backend.gitFlowFinish.mockResolvedValue({ conflict: true, done: [], remaining: ['Merge release/1.0 into main', 'Tag v1.0'] });
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigateByUrl').mockResolvedValue(true);
    const root = await render();

    item(await openMenu(root, 'release/1.0'), 'Finish release 1.0…').click();
    await vi.waitFor(() => expect(dialog()?.textContent).toContain('Tags main as v1.0'));
    dialogButton('Finish').click();

    await vi.waitFor(() => expect(dialog()?.textContent).toContain('stopped at a conflict'));
    expect(dialog()?.textContent).toContain('Nothing is done yet.');
    dialogButton('Go to Changes').click();

    await vi.waitFor(() => expect(navigate).toHaveBeenCalledWith('/changes'));
  });

  it('biedt zonder configuratie alleen Set up git flow aan, met het voorstel en de sleutels op verzoek', async () => {
    const proposal = gitFlowSettings({ configured: false, developExists: false });

    backend.gitFlowConfig.mockResolvedValue(proposal);
    const root = await render();
    const menu = await openMenu(root, 'main');

    expect(labels(menu).some((label) => label.startsWith('Start'))).toBe(false);
    item(menu, 'Set up git flow…').click();

    await vi.waitFor(() => expect(dialog()?.textContent).toContain('will be created from main'));
    expect(dialog()?.textContent).toContain("Writes to this repository's config and creates develop");
    expect(dialog()?.querySelector('.keys')).toBeNull();
    dialogButton('Show the 8 config keys').click();
    await vi.waitFor(() => expect(dialog()?.querySelector('.keys')?.textContent).toContain('gitflow.prefix.versiontag = v'));
    expect(backend.gitFlowInit).not.toHaveBeenCalled();
    dialogButton('Set up git flow').click();

    await vi.waitFor(() => expect(backend.gitFlowInit).toHaveBeenCalledWith(ROOT, proposal));
  });

  it('schrijft wat er in de dialoog is aangepast, en wacht bij een voorvoegsel zonder "/"', async () => {
    backend.gitFlowConfig.mockResolvedValue(gitFlowSettings({ configured: false, developExists: false }));
    const root = await render();

    item(await openMenu(root, 'main'), 'Set up git flow…').click();
    await vi.waitFor(() => expect(dialog()?.querySelectorAll('input')).toHaveLength(8));

    const [, develop, feature] = [...(dialog()?.querySelectorAll<HTMLInputElement>('input') ?? [])];

    feature.value = 'feat';
    feature.dispatchEvent(new Event('input'));
    await vi.waitFor(() => expect(dialog()?.textContent).toContain('End it with "/"'));
    expect(dialogButton('Set up git flow').disabled).toBe(true);

    feature.value = 'feat/';
    feature.dispatchEvent(new Event('input'));
    develop.value = 'dev';
    develop.dispatchEvent(new Event('input'));
    await vi.waitFor(() => expect(dialogButton('Set up git flow').disabled).toBe(false));
    dialogButton('Set up git flow').click();

    await vi.waitFor(() =>
      expect(backend.gitFlowInit).toHaveBeenCalledWith(ROOT, expect.objectContaining({ develop: 'dev', feature: 'feat/', developExists: false })),
    );
  });
});
