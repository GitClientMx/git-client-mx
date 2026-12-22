import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { ChangesStore } from '../../core/state/changes-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { ChangeKind } from '../../core/wails/backend';
import {
  comparison, createFakeBackend, FakeBackend, file, HEAD, provideFakeBackend, REPOSITORY, requestInfo, runningOperation, stash, status, worktree, worktreeList,
} from '../../testing/fake-backend';
import { WorkDossier } from './work-dossier';

describe('WorkDossier', () => {
  let backend: FakeBackend;

  beforeEach(async () => {
    backend = createFakeBackend();
    backend.status.mockResolvedValue({
      ...status([file('src/api/server.ts', { unstaged: ChangeKind.ChangeModified }), file('src/search/filters.ts', { staged: ChangeKind.ChangeAdded })]),
      upstream: 'origin/main',
    });
    backend.worktrees.mockResolvedValue(worktreeList([worktree({ editing: [{ name: 'api-docs', path: 'C:\\x', files: ['src/api/server.ts'] }] })]));
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
  });

  async function render(): Promise<HTMLElement> {

    const fixture = TestBed.createComponent(WorkDossier);

    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  /** De tekst van elk element, zonder extra witruimte. */
  function text(root: ParentNode, selector: string): string[] {

    return [...root.querySelectorAll(selector)].map((el) => el.textContent?.trim().replace(/\s+/g, ' ') ?? '');
  }

  it('toont de vijf vlakken: wat in de commit gaat, het bewijs en de commit in de beslissing', async () => {
    const root = await render();

    await vi.waitFor(() => expect(text(root, 'app-evidence-card .heading')).toEqual(['Clash ahead with api-docs', 'Up to date with origin/main']));

    expect(root.querySelector('h1')?.textContent).toContain('Your work on main');
    expect(root.querySelector('[aria-current="step"]')?.textContent).toContain('Committed');
    expect(text(root, '.change-group__title')).toEqual(['In the commit 1', 'Changes 1']);
    expect(root.querySelector('.decision__text')?.textContent?.trim()).toBe('1 file in the commit · 1 not');
    expect(text(root, '.decision .button')).toEqual(['Park everything…', 'Line by line in Changes', 'Commit to main']);
    // De knop van het commitpaneel zelf is weg: de commit staat in de beslissing.
    expect(root.querySelector('app-commit-panel .commit__button')).toBeNull();
  });

  it('commit met het bericht uit het paneel via de knop in de beslissing', async () => {
    const root = await render();
    const commit = (): HTMLButtonElement | null => root.querySelector<HTMLButtonElement>('.decision .button--primary');

    await vi.waitFor(() => expect(commit()?.textContent).toContain('Commit to main'));
    expect(commit()?.disabled).toBe(true);

    const summary = root.querySelector<HTMLInputElement>('app-commit-panel input.commit__title');

    summary!.value = 'Filter stations by line';
    summary!.dispatchEvent(new Event('input'));

    await vi.waitFor(() => expect(commit()?.disabled).toBe(false));
    commit()?.click();

    await vi.waitFor(() => expect(backend.commit).toHaveBeenCalledWith(REPOSITORY.root, 'Filter stations by line', false));
  });

  it('stelt commits voor onder Grouped, en laat Stage only these alleen die groep in de commit zetten', async () => {
    backend.status.mockResolvedValue({
      ...status([
        file('internal/services/a.go', { unstaged: ChangeKind.ChangeModified }),
        file('internal/services/a_test.go', { unstaged: ChangeKind.ChangeModified }),
        file('docs/x.md', { staged: ChangeKind.ChangeModified }),
      ]),
      upstream: 'origin/main',
    });

    const root = await render();
    const grouped = (): HTMLButtonElement | undefined => [...root.querySelectorAll<HTMLButtonElement>('.order__tab')].find((b) => b.textContent?.trim() === 'Grouped');

    await vi.waitFor(() => expect(grouped()).toBeDefined());
    grouped()?.click();

    await vi.waitFor(() => expect(text(root, '.group__title')).toEqual(['internal/services', 'Documentation']));
    expect(text(root, '.group:first-of-type .group__name')).toEqual(['internal/services/a.go', 'internal/services/a_test.go']);

    root.querySelector<HTMLButtonElement>('.group__head .button')?.click();

    // De bestanden van de groep gaan erin; wat al gestaged was en er niet bij hoort (docs/x.md) gaat eruit.
    await vi.waitFor(() => expect(backend.stage).toHaveBeenCalledWith(REPOSITORY.root, ['internal/services/a.go', 'internal/services/a_test.go']));
    expect(backend.unstage).toHaveBeenCalledWith(REPOSITORY.root, ['docs/x.md']);
  });

  it('onthoudt een bestand dat buiten de commit blijft, telt het niet als vergeten en laat het terugzetten', async () => {
    backend.keptOut.mockResolvedValue(['src/api/server.ts']);

    const root = await render();

    await vi.waitFor(() => expect(text(root, '.kept .group__name')).toEqual(['src/api/server.ts']));
    expect(root.querySelector('.decision__text')?.textContent?.trim()).toBe('1 file in the commit · 0 not');
    expect(text(root, 'app-evidence-card .heading')).toContain('1 file kept out of the commit');

    backend.keptOut.mockResolvedValue([]);
    root.querySelector<HTMLButtonElement>('.kept .button')?.click();

    await vi.waitFor(() => expect(backend.setKeptOut).toHaveBeenCalledWith(REPOSITORY.root, 'src/api/server.ts', false));
    await vi.waitFor(() => expect(root.querySelector('.kept')).toBeNull());
  });

  it('waarschuwt voor een geparkeerde stash die dezelfde bestanden raakt', async () => {
    backend.stashes.mockResolvedValue([stash({ message: 'half done' })]);
    backend.stashFiles.mockResolvedValue([{ path: 'src/api/server.ts', origPath: '', change: ChangeKind.ChangeModified, untracked: false, lines: null }]);

    const root = await render();

    await vi.waitFor(() => expect(text(root, 'app-evidence-card .heading')).toContain('Parked work touches 1 file you changed too'));
  });

  it('vraagt de bestanden van de stashes niet opnieuw als de status alleen opnieuw binnenkomt', async () => {
    backend.stashes.mockResolvedValue([stash({ message: 'half done' })]);
    backend.stashFiles.mockResolvedValue([{ path: 'src/api/server.ts', origPath: '', change: ChangeKind.ChangeModified, untracked: false, lines: null }]);

    const root = await render();

    await vi.waitFor(() => expect(text(root, 'app-evidence-card .heading')).toContain('Parked work touches 1 file you changed too'));
    // Zoals Go: elke keer een nieuw object, met dezelfde inhoud.
    const same = await backend.status(REPOSITORY.root);

    backend.status.mockImplementation(() => Promise.resolve(structuredClone(same)));
    backend.stashFiles.mockClear();
    backend.status.mockClear();

    await TestBed.inject(ChangesStore).refresh();
    await vi.waitFor(() => expect(backend.status).toHaveBeenCalled());
    TestBed.tick();

    expect(backend.stashFiles).not.toHaveBeenCalled();
  });

  it('stuurt tijdens een merge naar het conflict-dossier in plaats van een commit aan te bieden', async () => {
    backend.status.mockResolvedValue(status([file('src/api/server.ts', { staged: ChangeKind.ChangeModified })], HEAD, runningOperation()));

    const root = await render();

    await vi.waitFor(() => expect(text(root, '.decision .button')).toEqual(['Go to the operation']));
    expect(text(root, 'app-evidence-card .heading')[0]).toBe('An operation is in progress');
  });

  it('biedt Push aan als alles gecommit is maar nog niet gepusht', async () => {
    backend.status.mockResolvedValue({ ...status([]), upstream: 'origin/main', ahead: 2 });

    const root = await render();

    await vi.waitFor(() => expect(text(root, '.decision .button')).toEqual(['Push to origin/main']));
    expect(root.querySelector('[aria-current="step"]')?.textContent).toContain('Pushed');
    expect(root.querySelector('.decision__text')?.textContent?.trim()).toBe('2 commits to push');
  });

  it('biedt Publish aan voor een eigen branch zonder upstream, en na het pushen Merge into main…', async () => {
    const feature = { ...HEAD, branch: 'ontwerp/x' };

    backend.status.mockResolvedValue({ ...status([]), head: feature });
    backend.compare.mockResolvedValue(comparison({ onlyB: 1 }));
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const root = await render();

    await vi.waitFor(() => expect(text(root, '.decision .button')).toEqual([expect.stringContaining('Publish')]));
    expect(root.querySelector('.decision__text')?.textContent?.trim()).toBe('1 commit not on a remote yet');
    expect(text(root, 'app-evidence-card .heading')).toContain('1 commit not in main yet');

    backend.status.mockResolvedValue({ ...status([]), head: feature, upstream: 'origin/ontwerp/x' });
    await TestBed.inject(ChangesStore).refresh();

    await vi.waitFor(() => expect(text(root, '.decision .button')).toEqual(['Compare with main', 'Merge into main…']));
    expect(root.querySelector('.decision__text')?.textContent?.trim()).toBe('1 commit not in main yet');
  });

  it('opent de pull request als die er al is, en biedt anders Create pull request… aan', async () => {
    const feature = { ...HEAD, branch: 'ontwerp/x' };

    backend.status.mockResolvedValue({ ...status([]), head: feature, upstream: 'origin/ontwerp/x' });
    backend.compare.mockResolvedValue(comparison({ onlyB: 2 }));
    backend.pullRequestSupport.mockResolvedValue({ supported: true, name: 'pull request', host: 'codeberg.org', hasToken: true });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const root = await render();

    await vi.waitFor(() => expect(text(root, '.decision .button')).toEqual(['Compare with main', 'Merge into main…', 'Create pull request…']));

    backend.pullRequestStatus.mockResolvedValue(
      requestInfo({ supported: true, found: true, number: 12, title: 'Commit panel', state: 'open', base: 'main', url: 'https://codeberg.org/x/pulls/12' }),
    );
    backend.status.mockResolvedValue({ ...status([]), head: { ...feature, commit: 'd'.repeat(40) }, upstream: 'origin/ontwerp/x' });
    await TestBed.inject(ChangesStore).refresh();

    await vi.waitFor(() => expect(text(root, '.decision .button')).toEqual(['Compare with main', 'Open pull request #12']));
    root.querySelectorAll<HTMLButtonElement>('.decision .button')[1].click();
    expect(backend.openUrl).toHaveBeenCalledWith('https://codeberg.org/x/pulls/12');
  });

  it('vraagt bij Merge into main… eerst, en wisselt pas na Merge; annuleren wisselt niet', async () => {
    const feature = { ...HEAD, branch: 'ontwerp/x' };

    backend.status.mockResolvedValue({ ...status([]), head: feature, upstream: 'origin/ontwerp/x' });
    backend.compare.mockImplementation((_root, a, b) => Promise.resolve(comparison({ onlyB: a === 'main' && b === 'ontwerp/x' ? 2 : 0 })));
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const root = await render();
    const mergeButton = (): HTMLButtonElement => root.querySelectorAll<HTMLButtonElement>('.decision .button')[1];
    const dialogButton = (label: string): HTMLButtonElement | undefined =>
      [...document.querySelectorAll<HTMLButtonElement>('.cdk-dialog-container button')].find((button) => button.textContent?.trim() === label);

    await vi.waitFor(() => expect(mergeButton()?.textContent?.trim()).toBe('Merge into main…'));
    mergeButton().click();

    await vi.waitFor(() => expect(dialogButton('Cancel')).toBeDefined());
    expect(document.querySelector('.cdk-dialog-container')?.textContent).toContain('can move it forward');
    expect(backend.switchBranch).not.toHaveBeenCalled();

    dialogButton('Cancel')?.click();
    await vi.waitFor(() => expect(document.querySelector('.cdk-dialog-container')).toBeNull());
    expect(backend.switchBranch).not.toHaveBeenCalled();
    // De eerste ronde rondt af nadat de dialoog weg is; een mens klikt niet in dezelfde tik.
    await new Promise((resolve) => setTimeout(resolve, 20));

    mergeButton().click();
    await vi.waitFor(() => expect(dialogButton('Merge')).toBeDefined());
    dialogButton('Merge')?.click();

    await vi.waitFor(() => expect(backend.merge).toHaveBeenCalledWith(REPOSITORY.root, 'ontwerp/x', false));
    expect(backend.switchBranch).toHaveBeenCalledWith(REPOSITORY.root, 'main');
    expect(backend.switchBranch.mock.invocationCallOrder[0]).toBeLessThan(backend.merge.mock.invocationCallOrder[0]);
  });
});

