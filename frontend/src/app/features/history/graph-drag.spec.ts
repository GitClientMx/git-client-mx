import { TestBed } from '@angular/core/testing';

import { BranchStore } from '../../core/state/branch-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { RefKind } from '../../core/wails/backend';
import { createFakeBackend, entry, FakeBackend, page, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { HistoryPage } from './history-page';

/** Slepen in de graph: een branch of commit op een branch, het menu na het loslaten, en niets zonder dat menu. */
describe('HistoryPage, slepen in de graph', () => {
  let backend: FakeBackend;
  let root: HTMLElement;
  let under: Element | null = null;

  beforeEach(() => {
    // jsdom rekent geen layout uit; zonder hoogte tekent virtual scroll geen enkele rij.
    vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(600);
    // jsdom heeft ook geen elementFromPoint: wat er "onder de muis" ligt, bepaalt de test.
    document.elementFromPoint = () => under;
    localStorage.clear();
    backend = createFakeBackend();
    backend.log.mockResolvedValue(
      page([
        entry('aaaaaaa1', { subject: 'Nieuwste', parents: ['bbbbbbb2'], refs: [{ name: 'main', kind: RefKind.RefBranch, current: true }] }),
        entry('bbbbbbb2', { subject: 'Eigen werk', parents: [], refs: [{ name: 'feature', kind: RefKind.RefBranch, current: false }] }),
        entry('ccccccc3', { subject: 'Samenvoeging', parents: ['aaaaaaa1', 'bbbbbbb2'], refs: [{ name: 'origin/main', kind: RefKind.RefRemote, current: false }] }),
      ]),
    );
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  afterEach(() => {
    vi.restoreAllMocks();
    under = null;
    Reflect.deleteProperty(document, 'elementFromPoint');
  });

  async function render(): Promise<void> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    await TestBed.inject(BranchStore).load();

    const fixture = TestBed.createComponent(HistoryPage);

    await vi.waitFor(() => expect(backend.log).toHaveBeenCalled());
    await fixture.whenStable();
    root = fixture.nativeElement as HTMLElement;
    await vi.waitFor(() => expect(root.querySelector('[data-ref="feature"]')).not.toBeNull());
  }

  function chip(name: string): HTMLElement {

    return root.querySelector<HTMLElement>(`[data-ref="${name}"]`) as HTMLElement;
  }

  function row(hash: string): HTMLElement {

    return root.querySelector<HTMLElement>(`[data-hash="${hash}"] .commit__hash`) as HTMLElement;
  }

  function mouse(type: string, target: EventTarget, x: number, y: number, init: MouseEventInit = {}): void {

    target.dispatchEvent(new MouseEvent(type, { bubbles: true, cancelable: true, button: 0, clientX: x, clientY: y, ...init }));
  }

  /** Pakt `from` op, sleept een stuk en laat los boven `over` (of nergens). */
  function drag(from: HTMLElement, over: Element | null): void {

    mouse('pointerdown', from, 100, 100);
    under = over;
    mouse('pointermove', document, 140, 140);
    mouse('pointerup', document, 150, 150);
  }

  function menu(): HTMLElement | null {

    return root.ownerDocument.querySelector<HTMLElement>('app-graph-drop-menu');
  }

  function menuLabels(): string[] {

    return [...(menu()?.querySelectorAll('.menu__item > span:first-child') ?? [])].map((label) => label.textContent?.trim() ?? '');
  }

  function menuItem(text: string): HTMLButtonElement {

    return [...(menu()?.querySelectorAll<HTMLButtonElement>('.menu__item') ?? [])].find((item) => item.textContent?.includes(text)) as HTMLButtonElement;
  }

  function dialogButton(label: string): HTMLButtonElement | undefined {

    return [...document.querySelectorAll<HTMLButtonElement>('.cdk-overlay-container .button')].find((b) => b.textContent?.trim() === label);
  }

  it('toont na het loslaten van een branch op een branch het menu met merge en rebase, en doet nog niets', async () => {
    await render();
    drag(chip('feature'), chip('main'));

    await vi.waitFor(() => expect(menu()).not.toBeNull());
    expect(menuLabels()).toEqual(['Merge feature into main', 'Rebase feature onto main']);
    expect(backend.merge).not.toHaveBeenCalled();
    expect(backend.rebase).not.toHaveBeenCalled();
    expect(backend.switchBranch).not.toHaveBeenCalled();
  });

  it('merget via de bestaande dialoog: Merge in het menu, dan de bevestiging van de merge', async () => {
    await render();
    drag(chip('feature'), chip('main'));
    await vi.waitFor(() => expect(menu()).not.toBeNull());

    menuItem('Merge feature into main').click();

    await vi.waitFor(() => expect(dialogButton('Merge')).toBeDefined());
    expect(backend.merge).not.toHaveBeenCalled();
    expect(backend.switchBranch).not.toHaveBeenCalled();
    expect(menu()).toBeNull();

    dialogButton('Merge')?.click();

    await vi.waitFor(() => expect(backend.merge).toHaveBeenCalledWith(REPOSITORY.root, 'feature', false));
  });

  it('wisselt eerst naar de doelbranch, vraagt dat, en merget daarna', async () => {
    await render();
    drag(chip('main'), chip('feature'));
    await vi.waitFor(() => expect(menu()).not.toBeNull());

    expect(menuItem('Merge main into feature').textContent).toContain('The app switches to feature first');

    menuItem('Merge main into feature').click();
    await vi.waitFor(() => expect(dialogButton('Switch and continue')).toBeDefined());
    expect(backend.switchBranch).not.toHaveBeenCalled();

    dialogButton('Switch and continue')?.click();
    await vi.waitFor(() => expect(dialogButton('Merge')).toBeDefined());
    expect(backend.switchBranch).toHaveBeenCalledWith(REPOSITORY.root, 'feature');
    expect(backend.merge).not.toHaveBeenCalled();

    dialogButton('Merge')?.click();
    await vi.waitFor(() => expect(backend.merge).toHaveBeenCalledWith(REPOSITORY.root, 'main', false));
    expect(backend.switchBranch.mock.invocationCallOrder[0]).toBeLessThan(backend.merge.mock.invocationCallOrder[0]);
  });

  it('doet niets als het wisselen mislukt: de actie begint niet', async () => {
    backend.switchBranch.mockRejectedValue(new Error('local changes'));
    await render();
    drag(row('aaaaaaa1'), chip('feature'));
    await vi.waitFor(() => expect(menu()).not.toBeNull());

    menuItem('Cherry-pick aaaaaaa onto feature').click();
    await vi.waitFor(() => expect(dialogButton('Switch and continue')).toBeDefined());
    dialogButton('Switch and continue')?.click();

    await vi.waitFor(() => expect(backend.switchBranch).toHaveBeenCalled());
    await new Promise((resolve) => setTimeout(resolve, 50));
    expect(backend.cherryPick).not.toHaveBeenCalled();
  });

  it('wisselt bij een cherry-pick op een andere branch eerst, en past de commit daarna toe', async () => {
    await render();
    drag(row('aaaaaaa1'), chip('feature'));
    await vi.waitFor(() => expect(menu()).not.toBeNull());

    menuItem('Cherry-pick aaaaaaa onto feature').click();
    await vi.waitFor(() => expect(dialogButton('Switch and continue')).toBeDefined());
    dialogButton('Switch and continue')?.click();

    await vi.waitFor(() => expect(backend.cherryPick).toHaveBeenCalledWith(REPOSITORY.root, 'aaaaaaa1'));
    expect(backend.switchBranch.mock.invocationCallOrder[0]).toBeLessThan(backend.cherryPick.mock.invocationCallOrder[0]);
  });

  it('cherry-pickt zonder te wisselen als de doelbranch al uitgecheckt is', async () => {
    await render();
    drag(row('bbbbbbb2'), chip('main'));
    await vi.waitFor(() => expect(menu()).not.toBeNull());

    menuItem('Cherry-pick bbbbbbb onto main').click();

    await vi.waitFor(() => expect(backend.cherryPick).toHaveBeenCalledWith(REPOSITORY.root, 'bbbbbbb2'));
    expect(backend.switchBranch).not.toHaveBeenCalled();
  });

  it('rebaset de gesleepte branch, die daarvoor uitgecheckt wordt', async () => {
    await render();
    drag(chip('feature'), chip('main'));
    await vi.waitFor(() => expect(menu()).not.toBeNull());

    expect(menuItem('Rebase feature onto main').textContent).toContain('The app switches to feature first');

    menuItem('Rebase feature onto main').click();
    await vi.waitFor(() => expect(dialogButton('Switch and continue')).toBeDefined());
    dialogButton('Switch and continue')?.click();
    await vi.waitFor(() => expect(dialogButton('Rebase')).toBeDefined());
    dialogButton('Rebase')?.click();

    await vi.waitFor(() => expect(backend.rebase).toHaveBeenCalledWith(REPOSITORY.root, 'main'));
    expect(backend.switchBranch).toHaveBeenCalledWith(REPOSITORY.root, 'feature');
  });

  it('weigert een merge-commit te cherry-picken en een remote branch te rebasen', async () => {
    await render();
    drag(row('ccccccc3'), chip('main'));
    await vi.waitFor(() => expect(menu()).not.toBeNull());
    expect(menuItem('Cherry-pick ccccccc onto main').disabled).toBe(true);

    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
    await vi.waitFor(() => expect(menu()).toBeNull());

    drag(chip('origin/main'), chip('feature'));
    await vi.waitFor(() => expect(menu()).not.toBeNull());
    expect(menuItem('Merge origin/main into feature').disabled).toBe(false);
    expect(menuItem('Rebase origin/main onto feature').disabled).toBe(true);
  });

  it('doet niets bij loslaten ergens anders, op dezelfde branch, of op een remote branch', async () => {
    await render();

    drag(chip('feature'), null);
    drag(chip('feature'), chip('feature'));
    drag(chip('feature'), chip('origin/main'));
    await new Promise((resolve) => setTimeout(resolve, 20));

    expect(menu()).toBeNull();
    expect(backend.merge).not.toHaveBeenCalled();
    expect(backend.switchBranch).not.toHaveBeenCalled();
  });

  it('maakt van een klik met een wiebel geen sleep: de commit wordt gewoon gekozen', async () => {
    await render();
    under = chip('main');
    mouse('pointerdown', chip('feature'), 100, 100);
    mouse('pointermove', document, 102, 101);
    mouse('pointerup', document, 102, 101);
    chip('feature').click();

    expect(menu()).toBeNull();
    await vi.waitFor(() => expect(root.querySelector('.commit[aria-selected="true"]')?.getAttribute('data-hash')).toBe('bbbbbbb2'));
  });

  it('breekt de sleep af met Escape: loslaten daarna geeft geen menu', async () => {
    await render();
    mouse('pointerdown', chip('feature'), 100, 100);
    under = chip('main');
    mouse('pointermove', document, 140, 140);
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
    mouse('pointerup', document, 150, 150);
    await new Promise((resolve) => setTimeout(resolve, 20));

    expect(menu()).toBeNull();
  });

  it('sluit het menu met Escape of een klik ernaast, zonder iets te doen', async () => {
    await render();
    drag(chip('feature'), chip('main'));
    await vi.waitFor(() => expect(menu()).not.toBeNull());

    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
    await vi.waitFor(() => expect(menu()).toBeNull());

    drag(chip('feature'), chip('main'));
    await vi.waitFor(() => expect(menu()).not.toBeNull());
    mouse('pointerdown', root, 5, 5);
    await vi.waitFor(() => expect(menu()).toBeNull());

    expect(backend.merge).not.toHaveBeenCalled();
    expect(backend.rebase).not.toHaveBeenCalled();
    expect(backend.switchBranch).not.toHaveBeenCalled();
    expect(backend.cherryPick).not.toHaveBeenCalled();
  });

  it('sluit het menu met Escape op de keuze die de focus heeft', async () => {
    await render();
    drag(chip('feature'), chip('main'));
    await vi.waitFor(() => expect(document.activeElement).toBe(menuItem('Merge feature into main')));

    // cdkMenu leest `keyCode`; zonder die laat hij de toets ongemoeid en test dit niets.
    document.activeElement?.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', keyCode: 27, bubbles: true, cancelable: true }));

    await vi.waitFor(() => expect(menu()).toBeNull());
    expect(backend.merge).not.toHaveBeenCalled();
    expect(backend.switchBranch).not.toHaveBeenCalled();
  });

  it('laat de keuzes van de rechtsklik staan: het menu van een branch heeft nog Hide en Pin', async () => {
    await render();
    chip('feature').dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: 20, clientY: 20 }));

    await vi.waitFor(() => expect(document.querySelector('.cdk-overlay-container')?.textContent).toContain('Pin to the left'));
    expect(document.querySelector('.cdk-overlay-container')?.textContent).toContain('Hide');
  });
});
