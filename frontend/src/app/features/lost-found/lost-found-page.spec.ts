import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { ChangesStore } from '../../core/state/changes-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { createFakeBackend, FakeBackend, HEAD, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { reflogEntry } from '../../testing/fake-reflog';
import { snapshot } from '../../testing/fake-snapshot';
import { LostFoundPage } from './lost-found-page';

describe('LostFoundPage', () => {
  let backend: FakeBackend;

  // Na een `reset --hard HEAD~1` in de terminal: HEAD en main staan op de basis, de commit erna is verloren.
  const reset = reflogEntry(HEAD.commit, { action: 'reset', message: 'moving to HEAD~1', subject: 'Basis', time: new Date('2026-11-19T10:05:00Z') });
  const lost = reflogEntry('aaaaaaa', { subject: 'Weg', message: 'Weg', lost: true, time: new Date('2026-11-19T10:00:00Z') });
  const onMain = reflogEntry('aaaaaaa', { ref: 'main', subject: 'Weg', message: 'Weg', lost: true, time: new Date('2026-11-19T10:00:00Z') });
  const older = reflogEntry('bbbbbbb', { ref: 'main', action: 'commit (initial)', subject: 'Begin', message: 'Begin', time: new Date('2026-11-18T09:00:00Z') });

  beforeEach(() => {
    backend = createFakeBackend();
    backend.reflog.mockResolvedValue({ entries: [reset, lost, onMain, older], limited: false });
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    await TestBed.inject(ChangesStore).refresh();

    const fixture = TestBed.createComponent(LostFoundPage);
    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.querySelector('.entry')).not.toBeNull());
    await fixture.whenStable();

    return root;
  }

  function button(scope: ParentNode, label: string): HTMLButtonElement | undefined {

    return [...scope.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === label);
  }

  function rows(root: HTMLElement): string[] {

    return [...root.querySelectorAll('.entry')].map((row) => row.textContent?.replace(/\s+/g, ' ').trim() ?? '');
  }

  function row(root: HTMLElement, index: number): HTMLButtonElement {

    return root.querySelectorAll<HTMLButtonElement>('.entry')[index];
  }

  function menuItem(label: string): HTMLButtonElement | undefined {

    return [...document.querySelectorAll<HTMLButtonElement>('.cdk-overlay-container .menu__item')].find(
      (b) => b.querySelector(':scope > span')?.textContent?.trim() === label,
    );
  }

  it('toont waar HEAD en de branches stonden, wanneer en waarom, met de verloren commits gemarkeerd', async () => {
    const root = await render();

    expect(rows(root)).toHaveLength(4);
    expect(rows(root)[0]).toContain('Basis');
    expect(rows(root)[0]).toContain('HEAD reset: moving to HEAD~1');
    expect(rows(root)[0]).toContain('HEAD is here');
    expect(rows(root)[1]).toMatch(/^\d\d:\d\d Lost Weg HEAD commit/);
    expect(rows(root)[2]).toMatch(/^\d\d:\d\d Lost Weg main commit/);
    expect(rows(root)[3]).toContain('main commit (initial)');
    expect(rows(root)[3]).not.toContain('Lost');
    expect(root.querySelector('.toolbar__status')?.textContent?.replace(/\s+/g, ' ')).toContain('4 steps · 1 lost commit · last 30 days');
  });

  it('zegt het als de oudste regels ontbreken', async () => {
    backend.reflog.mockResolvedValue({ entries: [reset], limited: true });

    const root = await render();

    expect(root.querySelector('.toolbar__status')?.textContent).toContain('last 30 days, newest 500');
  });

  it('filtert op ref en op alleen de verloren commits', async () => {
    const root = await render();
    const select = root.querySelector<HTMLSelectElement>('select');

    expect([...(select?.options ?? [])].map((option) => option.textContent?.trim())).toEqual(['All refs', 'HEAD', 'main']);

    if (select !== null) {
      select.value = 'main';
      select.dispatchEvent(new Event('change'));
    }

    await vi.waitFor(() => expect(rows(root)).toHaveLength(2));

    button(root, 'Only lost commits')?.click();

    await vi.waitFor(() => expect(rows(root)).toHaveLength(1));
    expect(button(root, 'Only lost commits')?.getAttribute('aria-pressed')).toBe('true');
    expect(rows(root)[0]).toMatch(/^\d\d:\d\d Lost Weg main/);
  });

  it('toont de HEAD van een andere worktree met een eigen naam en filter', async () => {
    const agent = reflogEntry('a9', { ref: 'worktree agent-1', subject: 'Werk van de agent', lost: true });

    backend.reflog.mockResolvedValue({ entries: [agent, reset, onMain], limited: false });

    const root = await render();
    const select = root.querySelector<HTMLSelectElement>('select');

    expect([...(select?.options ?? [])].map((option) => option.textContent?.trim())).toEqual(['All refs', 'HEAD', 'main', 'worktree agent-1']);
    expect(root.querySelector('.entry__ref[title="HEAD of the worktree agent-1"]')?.textContent).toBe('worktree agent-1');

    if (select !== null) {
      select.value = 'worktree agent-1';
      select.dispatchEvent(new Event('change'));
    }

    await vi.waitFor(() => expect(rows(root)).toHaveLength(1));
    expect(rows(root)[0]).toContain('Werk van de agent');
  });

  it('legt uit wat de reflog is als er niets in staat', async () => {
    backend.reflog.mockResolvedValue({ entries: [], limited: false });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(LostFoundPage);
    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.textContent).toContain('Nothing in the reflog of the last 30 days.'));
    expect(root.textContent).toContain('also after commands in the terminal');
  });

  it('toont bij een stap zijn commit met bestanden en diff, zoals in Historie', async () => {
    const root = await render();

    row(root, 1).click();

    await vi.waitFor(() => expect(backend.commitDetails).toHaveBeenCalledWith(REPOSITORY.root, lost.hash));
    await vi.waitFor(() => expect(root.querySelector('app-commit-details')?.textContent).toContain(`Commit ${lost.hash}`));
    await vi.waitFor(() => expect(backend.commitDiff).toHaveBeenCalledWith(REPOSITORY.root, lost.hash, 'a.txt', '', false));
    expect(root.querySelector('app-diff-panel')).not.toBeNull();
    expect(root.querySelector('.step')?.textContent?.replace(/\s+/g, ' ')).toContain('HEAD moved here: commit');
    expect(root.querySelector('.step__lost')?.textContent).toContain('on no branch or tag');
    expect(row(root, 1).getAttribute('aria-current')).toBe('true');
  });

  it('zet een verloren commit terug als branch, met een naam die de gebruiker kiest', async () => {
    const root = await render();

    row(root, 1).click();
    await vi.waitFor(() => expect(button(root, 'Restore as branch…')).toBeDefined());
    button(root, 'Restore as branch…')?.click();

    await vi.waitFor(() => expect(document.querySelector<HTMLInputElement>('#prompt-input')?.value).toBe('restored-aaaaaaa'));

    const input = document.querySelector<HTMLInputElement>('#prompt-input');

    if (input !== null) {
      input.value = 'gered';
      input.dispatchEvent(new Event('input'));
    }

    // Standaard niet wisselen: de werkmap blijft zoals hij is.
    expect(document.querySelector<HTMLInputElement>('.dialog input[type="checkbox"]')?.checked).toBe(false);
    button(document.body, 'Create branch')?.click();

    await vi.waitFor(() => expect(backend.createBranch).toHaveBeenCalledWith(REPOSITORY.root, 'gered', lost.hash, false));
  });

  it('reset de huidige branch naar een stap, met de uitleg uit Historie', async () => {
    const root = await render();

    row(root, 3).click();
    await vi.waitFor(() => expect(button(root, 'Reset main to here…')?.disabled).toBe(false));
    button(root, 'Reset main to here…')?.click();

    await vi.waitFor(() => expect(document.querySelector('#reset-title')?.textContent).toContain('Reset main to bbbbbbb "Begin"?'));
    document.querySelector<HTMLInputElement>('input[value="hard"]')?.click();
    [...document.querySelectorAll<HTMLButtonElement>('.reset button')].find((b) => b.textContent?.trim() === 'Reset')?.click();

    await vi.waitFor(() => expect(backend.reset).toHaveBeenCalledWith(REPOSITORY.root, older.hash, 'hard'));
  });

  it('kan niet resetten naar waar HEAD al staat', async () => {
    const root = await render();

    row(root, 0).click();

    await vi.waitFor(() => expect(button(root, 'Reset main to here…')).toBeDefined());
    expect(button(root, 'Reset main to here…')?.disabled).toBe(true);
    expect(button(root, 'Restore as branch…')?.disabled).toBe(false);
  });

  it('opent met een rechtsklik het menu op een stap', async () => {
    const root = await render();

    row(root, 2).dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: 20, clientY: 20 }));

    await vi.waitFor(() => expect(menuItem('Restore as branch…')).toBeDefined());
    expect(document.querySelector('.cdk-overlay-container .menu__heading')?.textContent).toContain('aaaaaaa');
    expect(menuItem('Reset main to here…')?.disabled).toBe(false);
    // De rechtsklik kiest de stap ook: rechts staat dan zijn commit.
    await vi.waitFor(() => expect(row(root, 2).getAttribute('aria-current')).toBe('true'));

    menuItem('Restore as branch…')?.click();

    await vi.waitFor(() => expect(document.querySelector<HTMLInputElement>('#prompt-input')?.value).toBe('restored-aaaaaaa'));
    button(document.body, 'Create branch')?.click();

    await vi.waitFor(() => expect(backend.createBranch).toHaveBeenCalledWith(REPOSITORY.root, 'restored-aaaaaaa', onMain.hash, false));
  });

  it('toont in een tweede tab de snapshots van ongecommit werk, ook met de pijltjes', async () => {
    backend.snapshots.mockResolvedValue([snapshot('fffffff')]);
    const root = await render();
    const tabs = (): HTMLButtonElement[] => [...root.querySelectorAll<HTMLButtonElement>('[role="tab"]')];
    const tab = (label: string): HTMLButtonElement | undefined => tabs().find((b) => b.querySelector('.views__label')?.textContent?.trim() === label);

    expect(tab('Commits')?.getAttribute('aria-selected')).toBe('true');
    expect(backend.snapshots).not.toHaveBeenCalled();

    tab('Saved work')?.click();

    await vi.waitFor(() => expect(root.querySelector('app-snapshots-panel .snapshot')).not.toBeNull());
    expect(backend.snapshots).toHaveBeenCalledWith(REPOSITORY.root);
    expect(tab('Saved work')?.getAttribute('aria-selected')).toBe('true');
    expect(root.querySelector('.entry')).toBeNull();

    tab('Saved work')?.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowLeft', bubbles: true }));

    await vi.waitFor(() => expect(root.querySelector('.entry')).not.toBeNull());
    expect(tab('Commits')?.getAttribute('aria-selected')).toBe('true');
    expect(document.activeElement).toBe(tab('Commits'));
  });
});
