import { TestBed } from '@angular/core/testing';

import { FileNavigation } from '../../core/state/file-navigation';
import { RepositoryStore } from '../../core/state/repository-store';
import { ChangeKind } from '../../core/wails/backend';
import { TWO_HUNKS } from '../../testing/diff-fixture';
import { createFakeBackend, FakeBackend, file, provideFakeBackend, REPOSITORY, status } from '../../testing/fake-backend';
import { ChangesPage } from './changes-page';

describe('ChangesPage', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    backend.status.mockResolvedValue(
      status([
        file('README.md', { staged: ChangeKind.ChangeModified }),
        file('src/a.ts', { unstaged: ChangeKind.ChangeModified }),
        file('nieuw.txt', { unstaged: ChangeKind.ChangeUntracked }),
      ]),
    );
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(ChangesPage);

    await fixture.whenStable();
    await vi.waitFor(() => expect(backend.diff).toHaveBeenCalled());
    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  /** Een rechtsklik, zoals de webview hem doorgeeft. */
  function rightClick(target: Element | null | undefined): void {

    target?.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: 20, clientY: 20 }));
  }

  /** De labels in het open menu, zonder de uitleg eronder. */
  function menuLabels(): string[] {

    return [...document.querySelectorAll('.cdk-overlay-container .menu__item')].map((b) => b.querySelector(':scope > span')?.textContent?.trim() ?? '');
  }

  function menuItem(label: string): HTMLButtonElement | undefined {

    return [...document.querySelectorAll<HTMLButtonElement>('.cdk-overlay-container .menu__item')].find(
      (b) => b.querySelector(':scope > span')?.textContent?.trim() === label,
    );
  }

  // Regressie: twee Aria-listboxen in follow-modus pakten elkaar de selectie af (NG0103).
  it('rendert beide lijsten zonder dat ze om de selectie vechten', async () => {
    const errors = vi.spyOn(console, 'error');

    const root = await render();

    expect(errors).not.toHaveBeenCalled();
    expect(root.querySelectorAll('[role="option"]')).toHaveLength(3);
    expect(root.querySelector('[aria-selected="true"]')?.getAttribute('data-path')).toBe('src/a.ts');
    expect(backend.diff).toHaveBeenCalledTimes(1);
  });

  it('kiest een bestand als het de focus krijgt', async () => {
    const root = await render();
    const readme = root.querySelector<HTMLElement>('[data-path="README.md"]');

    readme?.dispatchEvent(new FocusEvent('focusin', { bubbles: true }));
    await vi.waitFor(() => expect(backend.diff).toHaveBeenLastCalledWith(REPOSITORY.root, 'README.md', '', 'staged', false));
  });

  it('zet alleen bij een gestaged bestand een label boven de diff, niet bij de werkmap', async () => {
    const root = await render();

    expect(root.querySelector('.panel__path')?.textContent).toContain('src/a.ts');
    expect(root.querySelector('.panel__label')).toBeNull();

    root.querySelector<HTMLElement>('[data-path="README.md"]')?.dispatchEvent(new FocusEvent('focusin', { bubbles: true }));
    await vi.waitFor(() => expect(root.querySelector('.panel__label')?.textContent?.trim()).toBe('Staged'));
  });

  it('staget met de knop in de regel', async () => {
    const root = await render();
    const button = root.querySelector<HTMLButtonElement>('[data-path="nieuw.txt"] button[aria-label="Stage"]');

    button?.click();

    await vi.waitFor(() => expect(backend.stage).toHaveBeenCalledWith(REPOSITORY.root, ['nieuw.txt']));
  });

  it('opent met een rechtsklik op een bestand een menu, kiest het bestand en staget het', async () => {
    const root = await render();

    rightClick(root.querySelector('[data-path="nieuw.txt"]'));
    await vi.waitFor(() => expect(menuItem('Stage')).toBeDefined());

    // Een nieuw bestand heeft nog geen historie.
    expect(menuLabels()).toEqual(['Stage', 'Discard changes…', 'Stash file…', 'Ignore…', 'Copy path']);
    await vi.waitFor(() => expect(backend.diff).toHaveBeenLastCalledWith(REPOSITORY.root, 'nieuw.txt', '', 'untracked', false));

    menuItem('Stage')?.click();
    await vi.waitFor(() => expect(backend.stage).toHaveBeenCalledWith(REPOSITORY.root, ['nieuw.txt']));
  });

  it('bergt vanuit het menu alleen dat bestand op, met het ingevulde bericht', async () => {
    const root = await render();

    rightClick(root.querySelector('[data-path="nieuw.txt"]'));
    await vi.waitFor(() => expect(menuItem('Stash file…')).toBeDefined());
    menuItem('Stash file…')?.click();

    await vi.waitFor(() => expect(document.querySelector('.cdk-overlay-container form')?.textContent).toContain('nieuw.txt goes into a stash'));
    document.querySelector<HTMLButtonElement>('.cdk-overlay-container button.button--primary')?.click();

    await vi.waitFor(() => expect(backend.stashPushPaths).toHaveBeenCalledWith(REPOSITORY.root, expect.stringContaining('Work on'), ['nieuw.txt']));
    expect(backend.stashPush).not.toHaveBeenCalled();
  });

  it('negeert een bestand met een regel in .gitignore, en biedt aan gevolgde bestanden uit de index te halen', async () => {
    backend.ignoreFile.mockResolvedValue({ pattern: '*.txt', added: true, tracked: ['oud.txt', 'map/oud2.txt'] });
    const root = await render();

    rightClick(root.querySelector('[data-path="nieuw.txt"]'));
    await vi.waitFor(() => expect(menuItem('Ignore…')).toBeDefined());
    menuItem('Ignore…')?.click();

    // Vier bereiken, elk met zijn regel; het kleinste (alleen dit bestand) staat gekozen.
    await vi.waitFor(() => expect(document.querySelectorAll('.ignore__option').length).toBe(4));
    expect(backend.ignorePattern).toHaveBeenCalledWith('nieuw.txt', 'extension');
    expect(document.querySelector<HTMLInputElement>('.ignore__option input:checked')?.closest('label')?.textContent).toContain('Only this file');

    document.querySelectorAll<HTMLInputElement>('.ignore__option input')[1].click();
    await vi.waitFor(() => expect(document.querySelector<HTMLButtonElement>('.ignore button.button--primary')?.disabled).toBe(false));
    document.querySelector<HTMLButtonElement>('.ignore button.button--primary')?.click();

    await vi.waitFor(() => expect(backend.ignoreFile).toHaveBeenCalledWith(REPOSITORY.root, 'nieuw.txt', 'extension'));

    // Twee bestanden zitten al in de index: de app vraagt of ze eruit moeten.
    await vi.waitFor(() => expect(document.querySelector('.cdk-dialog-container')?.textContent).toContain('2 files already tracked'));
    expect(document.querySelector('.cdk-dialog-container')?.textContent).toContain('map/oud2.txt');
    [...document.querySelectorAll<HTMLButtonElement>('.cdk-dialog-container button')].find((b) => b.textContent?.trim() === 'Stop tracking')?.click();

    await vi.waitFor(() => expect(backend.stopTracking).toHaveBeenCalledWith(REPOSITORY.root, ['oud.txt', 'map/oud2.txt']));
  });

  it('biedt historie en blame bij een bestand dat er al was, en unstaget in de gestagede lijst', async () => {
    const root = await render();

    rightClick(root.querySelector('[data-path="src/a.ts"]'));
    await vi.waitFor(() => expect(menuLabels()).toEqual(['Stage', 'Discard changes…', 'Stash file…', 'Ignore…', 'Ignore local changes…', 'History', 'Blame', 'Copy path']));

    rightClick(root.querySelector('[data-path="README.md"]'));
    await vi.waitFor(() => expect(menuLabels()).toEqual(['Unstage', 'Stash file…', 'History', 'Blame', 'Copy path']));
    menuItem('Unstage')?.click();
    await vi.waitFor(() => expect(backend.unstage).toHaveBeenCalledWith(REPOSITORY.root, ['README.md']));
  });

  it('negeert lokale wijzigingen pas na bevestiging', async () => {
    const root = await render();

    rightClick(root.querySelector('[data-path="src/a.ts"]'));
    await vi.waitFor(() => expect(menuItem('Ignore local changes…')).toBeDefined());
    menuItem('Ignore local changes…')?.click();
    await vi.waitFor(() => expect(document.querySelector('.cdk-overlay-container button.button--primary')).not.toBeNull());
    expect(backend.skipWorktree).not.toHaveBeenCalled();

    document.querySelector<HTMLButtonElement>('.cdk-overlay-container button.button--primary')?.click();

    await vi.waitFor(() => expect(backend.skipWorktree).toHaveBeenCalledWith(REPOSITORY.root, ['src/a.ts']));
  });

  it('biedt naast de gestagede bestanden aan alleen die op te bergen', async () => {
    const root = await render();
    const staged = [...root.querySelectorAll('.change-group__header')].find((header) => header.textContent?.includes('In the commit'));

    rightClick(staged);
    await vi.waitFor(() => expect(menuItem('Stash these files…')).toBeDefined());
    menuItem('Stash these files…')?.click();
    await vi.waitFor(() => expect(document.querySelector('.cdk-overlay-container button.button--primary')).not.toBeNull());
    document.querySelector<HTMLButtonElement>('.cdk-overlay-container button.button--primary')?.click();

    await vi.waitFor(() => expect(backend.stashPushPaths).toHaveBeenCalledWith(REPOSITORY.root, expect.any(String), ['README.md']));
  });

  it('staget met een rechtsklik naast de bestanden de hele groep', async () => {
    const root = await render();
    const unstaged = [...root.querySelectorAll('.change-group__header')].find((header) => header.textContent?.includes('Changes'));

    rightClick(unstaged);
    await vi.waitFor(() => expect(menuLabels()).toEqual(['Stage all', 'Discard all…']));
    menuItem('Stage all')?.click();

    await vi.waitFor(() => expect(backend.stage).toHaveBeenCalledWith(REPOSITORY.root, ['src/a.ts', 'nieuw.txt']));
  });

  describe('regels', () => {
    beforeEach(() => {
      backend.diff.mockResolvedValue(TWO_HUNKS);
      // jsdom rekent geen layout uit; zonder hoogte tekent virtual scroll geen enkele rij.
      vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(600);
    });

    afterEach(() => {
      vi.restoreAllMocks();
      document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = ''));
    });

    async function renderDiff(): Promise<HTMLElement> {

      const root = await render();

      await vi.waitFor(() => expect(root.querySelectorAll('[data-line-key]').length).toBeGreaterThan(0));

      return root;
    }

    function button(root: ParentNode, label: string): HTMLButtonElement | undefined {

      return [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === label);
    }

    it('staget gekozen regels via de werkbalk', async () => {
      const root = await renderDiff();

      expect(root.querySelector('.lines--hint')).not.toBeNull();
      root.querySelector<HTMLElement>('[data-line-key="1:1"]')?.click();
      await vi.waitFor(() => expect(root.querySelector('.lines__count')?.textContent).toBe('1 line selected'));

      button(root, 'Stage')?.click();

      await vi.waitFor(() => expect(backend.stageLines).toHaveBeenCalledWith(REPOSITORY.root, 'src/a.ts', [{ hunk: 1, header: '@@ -20,2 +20,3 @@', lines: [1] }]));
    });

    it('opent in de diff een menu met de hunk onder de muis, het bestand en de weergave', async () => {
      const root = await renderDiff();

      rightClick(root.querySelector('[data-line-key="1:1"]'));
      await vi.waitFor(() => expect(menuItem('Stage hunk')).toBeDefined());

      expect(menuLabels()).toEqual([
        'Copy',
        'Stage hunk',
        'Discard hunk',
        'Stash hunk…',
        'History of this line',
        'History of a function…',
        'History',
        'Blame',
        'Open in diff tool',
        'Copy path',
        'Ignore whitespace',
        'Color the code',
        'Structure',
        'Unified',
        'Split',
      ]);
      // Niets geselecteerd, dus niets te kopiëren; de weergave staat onder elkaar.
      expect(menuItem('Copy')?.disabled).toBe(true);
      expect(menuItem('Unified')?.getAttribute('aria-checked')).toBe('true');
      expect(menuItem('Ignore whitespace')?.getAttribute('aria-checked')).toBe('false');

      menuItem('Stage hunk')?.click();
      await vi.waitFor(() => expect(backend.stageLines).toHaveBeenCalled());
      expect(backend.stageLines.mock.calls[0][2].map((selection) => selection.hunk)).toEqual([1]);
    });

    it('toont de geschiedenis van een regel uit de werkmap in Blame', async () => {
      const showBlame = vi.spyOn(TestBed.inject(FileNavigation), 'showBlame').mockResolvedValue(undefined);
      const root = await renderDiff();

      // Regel 1:1 is "nieuw", regel 21 in de werkmap; de backend rekent hem om naar HEAD.
      rightClick(root.querySelector('[data-line="1:1"] .diff__content'));
      await vi.waitFor(() => expect(menuItem('History of this line')).toBeDefined());
      menuItem('History of this line')?.click();

      expect(showBlame).toHaveBeenCalledWith('src/a.ts', '', { lines: { start: 21, end: 21 } });
    });

    it('zet gekozen regels in het menu van de diff', async () => {
      const root = await renderDiff();

      root.querySelector<HTMLElement>('[data-line-key="1:1"]')?.click();
      await vi.waitFor(() => expect(root.querySelector('.lines__count')?.textContent).toBe('1 line selected'));

      rightClick(root.querySelector('[data-line-key="1:1"]'));
      await vi.waitFor(() => expect(menuItem('Stage selected lines')).toBeDefined());
      expect(menuItem('Discard selected lines')).toBeDefined();
      menuItem('Clear selection')?.click();

      await vi.waitFor(() => expect(root.querySelector('.lines__count')).toBeNull());
    });

    it('bergt gekozen regels op met een omschrijving', async () => {
      const root = await renderDiff();

      root.querySelector<HTMLElement>('[data-line-key="1:1"]')?.click();
      await vi.waitFor(() => expect(button(root, 'Stash…')).toBeDefined());
      button(root, 'Stash…')?.click();

      const confirmButton = () => button(document.querySelector('.cdk-overlay-container') ?? document, 'Stash');

      await vi.waitFor(() => expect(confirmButton()).toBeDefined());
      expect(backend.stashPushLines).not.toHaveBeenCalled();
      confirmButton()?.click();

      await vi.waitFor(() =>
        expect(backend.stashPushLines).toHaveBeenCalledWith(REPOSITORY.root, expect.any(String), 'src/a.ts', [{ hunk: 1, header: '@@ -20,2 +20,3 @@', lines: [1] }]),
      );
      await vi.waitFor(() => expect(root.querySelector('.lines__count')).toBeNull());
    });

    it('vraagt het eerst voordat een hunk wordt weggegooid', async () => {
      const root = await renderDiff();

      root.querySelectorAll<HTMLButtonElement>('.diff__hunk-action')[1].click();
      await vi.waitFor(() => expect(document.querySelector('.confirm .dialog__title')?.textContent).toBe('Discard lines?'));
      expect(backend.discardLines).not.toHaveBeenCalled();

      button(document.querySelector('.confirm') ?? document, 'Discard')?.click();
      await vi.waitFor(() => expect(backend.discardLines).toHaveBeenCalledWith(REPOSITORY.root, 'src/a.ts', [{ hunk: 0, header: '@@ -1,3 +1,3 @@', lines: [1, 2] }]));
    });
  });

  describe('de bestandenlijst (canvas D7)', () => {

    function titles(root: HTMLElement): string[] {

      return [...root.querySelectorAll('.change-group__title')].map((title) => title.textContent?.replace(/\s+/g, ' ').trim() ?? '');
    }

    it('noemt de groepen In the commit en Changes, met rustige knoppen en een samenvatting', async () => {
      const root = await render();

      expect(titles(root)).toEqual(['In the commit 1', 'Changes 2']);
      expect(root.querySelector('.files__summary')?.textContent).toBe('3 files · 1 in the commit');
      expect([...root.querySelectorAll('.change-group__actions .quiet')].map((button) => button.textContent?.trim())).toEqual(['Unstage all', 'Discard all…', 'Stage all']);
      expect(root.querySelector('.change-group__empty')).toBeNull();
    });

    it('zegt wat je moet doen zolang er niets in de commit zit', async () => {
      backend.status.mockResolvedValue(status([file('src/a.ts', { unstaged: ChangeKind.ChangeModified })]));

      const root = await render();

      expect(root.querySelector('.change-group__empty')?.textContent).toContain('Nothing in the commit yet');
      expect([...root.querySelectorAll('.change-group__actions .quiet')].map((button) => button.textContent?.trim())).toEqual(['Discard all…', 'Stage all']);
    });

    it('zet in de boom de map die alles deelt één keer boven de bestanden', async () => {
      backend.status.mockResolvedValue(
        status([
          file('frontend/src/app/features/changes/a.ts', { unstaged: ChangeKind.ChangeModified }),
          file('frontend/src/app/features/dossiers/b.ts', { unstaged: ChangeKind.ChangeDeleted }),
        ]),
      );

      const root = await render();

      root.querySelector<HTMLButtonElement>('.view-switch__option[aria-label="Tree"]')?.click();

      await vi.waitFor(() => expect(root.querySelector('.files__prefix')?.textContent).toBe('frontend/src/app/features/'));
      expect([...root.querySelectorAll('.folder__name')].map((name) => name.textContent)).toEqual(['changes', 'dossiers']);
      expect([...root.querySelectorAll('.folder__count')].map((count) => count.textContent)).toEqual(['1', '1']);
      expect(root.querySelector('.file__name--deleted')?.textContent).toBe('b.ts');
    });

    it('staget het gekozen bestand met Spatie', async () => {
      const root = await render();
      const option = [...root.querySelectorAll<HTMLElement>('[aria-label="Unstaged files"] .file')].find((row) => row.textContent?.includes('a.ts'));

      option?.focus();
      await vi.waitFor(() => expect(option?.getAttribute('aria-selected')).toBe('true'));
      option?.dispatchEvent(new KeyboardEvent('keydown', { key: ' ', bubbles: true, cancelable: true }));

      await vi.waitFor(() => expect(backend.stage).toHaveBeenCalledWith(REPOSITORY.root, ['src/a.ts']));
    });
  });
});

