import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { BoundaryFile, TreeItem } from '../../core/wails/backend';
import { agentWorktree, createFakeBackend, FakeBackend, mergeQueueList, provideFakeBackend, queueItem, REPOSITORY, worktree, worktreeList } from '../../testing/fake-backend';
import { boundaryChange, boundaryLine, boundaryText, mergedBoundaryFiles } from './boundaries';
import { checksButton, fromChecks, openBoard } from '../../testing/worktrees-page';
import { WorktreesPage } from './worktrees-page';

/** Een bestand binnen een grens; standaard een migratie die de agent committe. */
function boundaryFile(overrides: Partial<BoundaryFile> = {}): BoundaryFile {

  return {
    file: 'database/migrations/001.sql',
    pattern: 'database/migrations/**',
    reason: 'Migrations run on production',
    uncommitted: false,
    committed: true,
    ...overrides,
  };
}

describe('Grenzen voor agents in de cockpit', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(WorktreesPage);
    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.textContent).not.toContain('Loading…'));
    await fixture.whenStable();

    return root;
  }

  function button(scope: ParentNode, label: string): HTMLButtonElement | undefined {

    return [...scope.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === label);
  }

  function texts(scope: ParentNode, selector: string): string[] {

    return [...scope.querySelectorAll(selector)].map((element) => element.textContent?.replace(/\s+/g, ' ').trim() ?? '');
  }

  /** Wacht tot het merge-dossier er is, met het bericht: dan staat alles erin. */
  async function dossier(): Promise<HTMLElement> {

    return vi.waitFor(() => {
      const panel = document.querySelector<HTMLElement>('.dossier');

      expect(panel?.querySelector('.dialog__title')?.textContent).toBe('Merge agent/one into main?');
      expect(panel?.querySelector('textarea')).not.toBeNull();

      return panel as HTMLElement;
    });
  }

  /** Per bestand binnen een grens in het dossier: het bestand, de reden (als die er is) en de grens. */
  function boundaryRows(panel: HTMLElement): string[][] {

    return [...panel.querySelectorAll('.dossier__boundary')].map((row) => [...row.children].map((part) => part.textContent?.trim() ?? ''));
  }

  /** Het vinkje bij de grenzen in het dossier. */
  function boundaryCheck(panel: HTMLElement): HTMLInputElement | null {

    return panel.querySelector<HTMLInputElement>('.dossier__check input');
  }

  /** De velden van de dialoog met grenzen: per regel het pad en de reden. */
  function fields(): HTMLInputElement[] {

    return [...document.querySelectorAll<HTMLInputElement>('.boundaries input')];
  }

  /** Typt zoals een gebruiker: met de focus in het veld. */
  function type(input: HTMLInputElement, value: string): void {

    input.focus();
    input.value = value;
    input.dispatchEvent(new Event('input'));
  }

  it('markeert een worktree die bestanden binnen een grens raakt, in de lijst en in het detailpaneel', async () => {
    backend.worktrees.mockResolvedValue(
      worktreeList([
        worktree(),
        agentWorktree('one', {
          changed: 1,
          boundaries: [
            boundaryFile({ uncommitted: true, committed: false }),
            boundaryFile({ file: 'composer.lock', pattern: 'composer.lock', reason: '', uncommitted: true, committed: true }),
          ],
        }),
        agentWorktree('two', { boundaries: [boundaryFile({ file: '.github/workflows/ci.yml', pattern: '.github/**', reason: 'CI is mine' })] }),
        agentWorktree('three'),
      ]),
    );

    const root = await render();
    const [one, two, three] = [...root.querySelectorAll<HTMLElement>('.pick')];

    expect(texts(one, '.chip')).toEqual(['Inside a boundary: 2 files']);
    // De tooltip noemt de bestanden met de reden en de grens.
    expect(one.querySelector<HTMLElement>('.chip')?.title).toBe(
      'database/migrations/001.sql: Migrations run on production (database/migrations/**)\ncomposer.lock (composer.lock)',
    );
    expect(texts(two, '.chip')).toEqual(['Inside a boundary: .github/workflows/ci.yml']);
    expect(texts(three, '.chip')).toEqual([]);

    // Het bewijs van de gekozen agent noemt per bestand de grens, de reden en hoe hij het veranderde.
    await vi.waitFor(() =>
      expect(texts(root, '[aria-label="Boundaries for agents"] .boundary-line')).toEqual([
        'database/migrations/001.sql is inside the boundary database/migrations/**: Migrations run on production · not committed yet',
        'composer.lock is inside the boundary composer.lock · committed, and changed again since',
      ]),
    );
  });

  it('noemt bij Merge into … de bestanden en de redenen in het dossier, en merget pas na een vinkje', async () => {
    const one = agentWorktree('one', {
      boundaries: [
        boundaryFile(),
        boundaryFile({ file: 'composer.lock', pattern: 'composer.lock', reason: '' }),
        // Nog niet gecommit: dat komt niet mee met de merge.
        boundaryFile({ file: 'database/migrations/002.sql', uncommitted: true, committed: false }),
      ],
    });

    backend.worktrees.mockResolvedValue(worktreeList([worktree(), one]));

    const root = await render();

    button(root, 'Merge into main…')?.click();

    // Eén vraag: het dossier, met de grenzen bovenaan; geen tweede dialoog erachter.
    const panel = await dossier();

    expect(texts(panel, '.dossier__boundaries .dossier__line')).toEqual(['agent/one changes 2 files inside the boundaries you set for agents.']);
    expect(boundaryRows(panel)).toEqual([
      ['database/migrations/001.sql', 'Migrations run on production', 'database/migrations/**'],
      ['composer.lock', 'composer.lock'],
    ]);
    expect(button(panel, 'Merge anyway')?.disabled).toBe(true);
    expect(button(panel, 'Merge anyway')?.classList).toContain('button--danger');

    boundaryCheck(panel)?.click();
    await vi.waitFor(() => expect(button(panel, 'Merge anyway')?.disabled).toBe(false));
    button(panel, 'Merge anyway')?.click();
    await vi.waitFor(() => expect(backend.mergeWithMessage).toHaveBeenCalledWith(REPOSITORY.root, 'agent/one', expect.any(String)));
    expect(document.querySelectorAll('.confirm')).toHaveLength(0);
  });

  it('annuleren in het dossier merget niets, ook niet met het vinkje', async () => {
    backend.worktrees.mockResolvedValue(worktreeList([worktree(), agentWorktree('one', { boundaries: [boundaryFile()] })]));

    const root = await render();

    button(root, 'Merge into main…')?.click();

    const panel = await dossier();

    boundaryCheck(panel)?.click();
    button(panel, 'Cancel')?.click();
    await vi.waitFor(() => expect(document.querySelector('.dossier')).toBeNull());
    expect(backend.mergeWithMessage).not.toHaveBeenCalled();
    expect(backend.merge).not.toHaveBeenCalled();
  });

  it('vraagt geen vinkje als alleen ongecommit werk binnen een grens valt', async () => {
    const one = agentWorktree('one', { changed: 1, boundaries: [boundaryFile({ uncommitted: true, committed: false })] });

    backend.worktrees.mockResolvedValue(worktreeList([worktree(), one]));

    const root = await render();

    button(root, 'Merge into main…')?.click();

    const panel = await dossier();

    expect(panel.querySelector('.dossier__boundaries')).toBeNull();
    expect(button(panel, 'Merge into main')?.classList).not.toContain('button--danger');
    button(panel, 'Merge into main')?.click();
    await vi.waitFor(() => expect(backend.mergeWithMessage).toHaveBeenCalledWith(REPOSITORY.root, 'agent/one', expect.any(String)));
  });

  it('vraagt in de merge-wachtrij het vinkje voordat de proef-merge in main komt; opnieuw testen kan zonder', async () => {
    const one = agentWorktree('one', { boundaries: [boundaryFile()] });

    backend.worktrees.mockResolvedValue(worktreeList([worktree(), one]));
    backend.mergeQueue.mockResolvedValue(mergeQueueList([queueItem('one')]));

    const root = await render();

    await openBoard(root, 'Merge queue');

    const card = await vi.waitFor(() => {
      const element = root.querySelector<HTMLElement>('.card');

      expect(element).not.toBeNull();

      return element as HTMLElement;
    });

    button(card, 'Merge into main')?.click();

    const panel = await dossier();

    expect(boundaryRows(panel)).toEqual([['database/migrations/001.sql', 'Migrations run on production', 'database/migrations/**']]);
    expect(button(panel, 'Merge anyway')?.disabled).toBe(true);

    // Een ander bericht merget nog niets, maar maakt een nieuwe proef-merge: daar hoort geen vinkje bij.
    const field = panel.querySelector('textarea') as HTMLTextAreaElement;
    const original = field.value;

    field.value = "Merge branch 'agent/one': in my own words";
    field.dispatchEvent(new Event('input'));
    await vi.waitFor(() => expect(button(panel, 'Retest with this message')?.disabled).toBe(false));
    expect(boundaryCheck(panel)).toBeNull();

    // Terug naar het voorgestelde bericht: dan is het weer mergen, met het vinkje.
    field.value = original;
    field.dispatchEvent(new Event('input'));
    await vi.waitFor(() => expect(button(panel, 'Merge anyway')?.disabled).toBe(true));
    boundaryCheck(panel)?.click();
    await vi.waitFor(() => expect(button(panel, 'Merge anyway')?.disabled).toBe(false));
    button(panel, 'Merge anyway')?.click();
    await vi.waitFor(() => expect(backend.landMerge).toHaveBeenCalledWith(REPOSITORY.root, one.path));
    expect(backend.setMergeMessage).not.toHaveBeenCalled();
  });

  it('bewerkt de grenzen via de toolbar, en laadt daarna de worktrees opnieuw', async () => {
    const root = await render();
    const loads = backend.worktrees.mock.calls.length;

    // Zonder grenzen begint de dialoog met een lege regel.
    (await fromChecks(root, 'Boundaries')).click();
    await vi.waitFor(() => expect(fields()).toHaveLength(2));
    type(fields()[0], 'database/migrations/**');
    type(fields()[1], 'Migrations run on production');

    button(document.querySelector('.boundaries') as HTMLElement, 'Add boundary')?.click();
    await vi.waitFor(() => expect(fields()).toHaveLength(4));
    type(fields()[2], 'composer.lock');

    button(document.querySelector('.boundaries') as HTMLElement, 'Save')?.click();
    await vi.waitFor(() =>
      expect(backend.saveAgentBoundaries).toHaveBeenCalledWith(REPOSITORY.root, [
        { pattern: 'database/migrations/**', reason: 'Migrations run on production' },
        { pattern: 'composer.lock', reason: '' },
      ]),
    );
    await vi.waitFor(() => expect(document.querySelector('.boundaries')).toBeNull());
    expect(backend.worktrees.mock.calls.length).toBeGreaterThan(loads);

    // Checks telt ze, en het menu noemt het aantal.
    await vi.waitFor(() => expect(checksButton(root)?.textContent?.trim()).toBe('Checks: 2 boundaries'));

    const item = await fromChecks(root, 'Boundaries');

    expect(item.querySelector('.checks__value')?.textContent?.trim()).toBe('2');

    // Opnieuw openen toont ze; een regel weghalen en bewaren.
    item.click();
    await vi.waitFor(() => expect(fields().map((field) => field.value)).toEqual(['database/migrations/**', 'Migrations run on production', 'composer.lock', '']));
    document.querySelector<HTMLButtonElement>('.boundaries button[aria-label="Remove boundary 1"]')?.click();
    await vi.waitFor(() => expect(fields()).toHaveLength(2));
    button(document.querySelector('.boundaries') as HTMLElement, 'Save')?.click();
    await vi.waitFor(() => expect(backend.saveAgentBoundaries).toHaveBeenLastCalledWith(REPOSITORY.root, [{ pattern: 'composer.lock', reason: '' }]));
    await vi.waitFor(() => expect(checksButton(root)?.textContent?.trim()).toBe('Checks: 1 boundary'));
  });

  it('houdt de dialoog open met de melding als de backend een grens weigert', async () => {
    backend.saveAgentBoundaries.mockRejectedValue(new AppError('invalid_argument', 'boundary "[abc": the pattern is malformed'));

    const root = await render();

    (await fromChecks(root, 'Boundaries')).click();
    await vi.waitFor(() => expect(fields()).toHaveLength(2));
    type(fields()[0], '[abc');
    button(document.querySelector('.boundaries') as HTMLElement, 'Save')?.click();

    await vi.waitFor(() => expect(document.querySelector('.boundaries [role="alert"]')?.textContent).toBe('Not saved: boundary "[abc": the pattern is malformed.'));
    expect(fields()[0].value).toBe('[abc');
    expect(checksButton(root)?.textContent?.trim()).toBe('Checks: off');
  });

  it('zet een suggestie als kaart neer, met de focus in de reden, en laat hem dan uit de rij', async () => {
    const root = await render();

    (await fromChecks(root, 'Boundaries')).click();
    await vi.waitFor(() => expect(fields()).toHaveLength(2));
    expect(document.querySelector('.boundaries__caps')?.textContent).toContain('No boundaries yet');

    document.querySelector<HTMLButtonElement>('[aria-label="Add boundary .github/**"]')?.click();

    // De lege eerste kaart krijgt het pad; de reden heeft de focus.
    await vi.waitFor(() => expect(fields().map((field) => field.value)).toEqual(['.github/**', '']));
    await vi.waitFor(() => expect(document.activeElement).toBe(fields()[1]));
    expect(document.querySelector('[aria-label="Add boundary .github/**"]')).toBeNull();
    expect(document.querySelector('.boundaries__caps')?.textContent?.trim()).toBe('1 boundary');
  });

  it('meldt hetzelfde pad twee keer en een reden zonder pad bij de kaart, en bewaart dan niet', async () => {
    const root = await render();

    (await fromChecks(root, 'Boundaries')).click();
    await vi.waitFor(() => expect(fields()).toHaveLength(2));
    type(fields()[0], 'LICENSE');
    button(document.querySelector('.boundaries') as HTMLElement, 'Add boundary')?.click();
    await vi.waitFor(() => expect(fields()).toHaveLength(4));
    type(fields()[2], 'license/');

    await vi.waitFor(() => expect(document.querySelector('.boundary__problem')?.textContent).toBe('Same path as boundary 1 (paths are not case-sensitive).'));

    type(fields()[2], '');
    type(fields()[3], 'Keep the API stable');
    button(document.querySelector('.boundaries') as HTMLElement, 'Save')?.click();

    await vi.waitFor(() => expect(document.querySelector('.boundary__problem')?.textContent).toBe('Give a path, or remove this boundary.'));
    expect(document.querySelector('.boundaries [role="alert"]')?.textContent).toBe('Not saved: 1 boundary needs a look.');
    expect(backend.saveAgentBoundaries).not.toHaveBeenCalled();
  });

  it('vult het pad aan uit de mappen en bestanden in HEAD, een map tegelijk', async () => {
    backend.browseTree.mockImplementation((_root, _hash, dir) =>
      Promise.resolve(
        dir === ''
          ? { hash: '', dir: '', entries: [
              { name: 'frontend', path: 'frontend', kind: 'directory', size: 0 },
              { name: 'docs', path: 'docs', kind: 'directory', size: 0 },
              { name: 'README.md', path: 'README.md', kind: 'file', size: 10 },
            ] }
          : { hash: '', dir, entries: [
              { name: 'src', path: 'frontend/src', kind: 'directory', size: 0 },
              { name: 'scripts', path: 'frontend/scripts', kind: 'directory', size: 0 },
              { name: 'package.json', path: 'frontend/package.json', kind: 'file', size: 10 },
            ] },
      ),
    );
    const root = await render();
    const options = (): string[] => [...document.querySelectorAll('.completion__path')].map((option) => option.textContent?.trim() ?? '');
    const key = (input: HTMLInputElement, name: string): void => {
      input.dispatchEvent(new KeyboardEvent('keydown', { key: name, bubbles: true, cancelable: true }));
    };

    (await fromChecks(root, 'Boundaries')).click();
    await vi.waitFor(() => expect(fields()).toHaveLength(2));

    type(fields()[0], 'f');
    await vi.waitFor(() => expect(options()).toEqual(['frontend/']));
    expect(backend.browseTree).toHaveBeenCalledWith(REPOSITORY.root, REPOSITORY.head.commit, '');
    expect(fields()[0].getAttribute('aria-expanded')).toBe('true');

    // Tab gaat de map in, en de lijst toont wat erin staat.
    key(fields()[0], 'Tab');
    await vi.waitFor(() => expect(fields()[0].value).toBe('frontend/'));
    await vi.waitFor(() => expect(options()).toEqual(['frontend/src/', 'frontend/scripts/', 'frontend/package.json']));

    type(fields()[0], 'frontend/S');
    await vi.waitFor(() => expect(options()).toEqual(['frontend/src/', 'frontend/scripts/']));
    key(fields()[0], 'ArrowDown');
    key(fields()[0], 'Enter');
    await vi.waitFor(() => expect(fields()[0].value).toBe('frontend/scripts'));
    expect(document.querySelector('.completion')).toBeNull();
    expect(document.querySelector('.boundaries')).not.toBeNull();

    // Een patroon met * krijgt geen lijst, en Esc sluit hem zonder de dialoog te sluiten.
    type(fields()[0], 'R');
    await vi.waitFor(() => expect(options()).toEqual(['README.md']));
    key(fields()[0], 'Escape');
    await vi.waitFor(() => expect(document.querySelector('.completion')).toBeNull());
    expect(document.querySelector('.boundaries')).not.toBeNull();
    type(fields()[0], '*.lo');
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(document.querySelector('.completion')).toBeNull();
  });

  it('opent de lijst niet meer als het padveld de focus al kwijt is wanneer de map binnenkomt', async () => {
    let answer: (entries: TreeItem[]) => void = () => undefined;

    backend.browseTree.mockReturnValue(new Promise((resolve) => {
      answer = (entries) => resolve({ hash: '', dir: '', entries });
    }));
    const root = await render();

    (await fromChecks(root, 'Boundaries')).click();
    await vi.waitFor(() => expect(fields()).toHaveLength(2));

    type(fields()[0], 'f');
    await vi.waitFor(() => expect(backend.browseTree).toHaveBeenCalled());
    fields()[1].focus();
    answer([{ name: 'frontend', path: 'frontend', kind: 'directory', size: 0 }]);
    await new Promise((resolve) => setTimeout(resolve, 20));

    expect(document.querySelector('.completion')).toBeNull();
    expect(fields()[0].getAttribute('aria-expanded')).toBe('false');
  });

  it('telt meer grenzen als boundaries en zegt dat je vóór een bewerking gevraagd wordt', async () => {
    backend.agentBoundaries.mockResolvedValue([
      { pattern: 'LICENSE', reason: '' },
      { pattern: 'README.md', reason: '' },
    ]);
    const root = await render();

    (await fromChecks(root, 'Boundaries')).click();

    await vi.waitFor(() => expect(document.querySelector('.boundaries__caps')?.textContent?.trim()).toBe('2 boundaries'));
    expect(document.querySelector('.boundaries__steps')?.textContent).toContain('Claude Code asks you before it edits one');
  });

  it('laat een compleet getypt pad staan bij Enter, ook als een langere naam ermee begint', async () => {
    backend.browseTree.mockResolvedValue({ hash: '', dir: '', entries: [
      { name: 'docs-oud', path: 'docs-oud', kind: 'directory', size: 0 },
      { name: 'docs', path: 'docs', kind: 'directory', size: 0 },
    ] });
    const root = await render();

    (await fromChecks(root, 'Boundaries')).click();
    await vi.waitFor(() => expect(fields()).toHaveLength(2));
    type(fields()[0], 'docs');
    await vi.waitFor(() => expect(document.querySelector('.completion')).not.toBeNull());
    fields()[0].dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }));

    await vi.waitFor(() => expect(document.querySelector('.completion')).toBeNull());
    expect(fields()[0].value).toBe('docs');
  });

  it('laat de grenzen van de repository zien zoals ze bewaard zijn', async () => {
    backend.agentBoundaries.mockResolvedValue([{ pattern: '.github/**', reason: 'CI is mine' }]);

    const root = await render();

    await vi.waitFor(() => expect(checksButton(root)?.textContent?.trim()).toBe('Checks: 1 boundary'));
    expect(backend.agentBoundaries).toHaveBeenCalledWith(REPOSITORY.root);
  });
});

describe('boundaries', () => {
  it('schrijft kort welke bestanden binnen een grens vallen', () => {
    expect(boundaryText([boundaryFile()])).toBe('Inside a boundary: database/migrations/001.sql');
    expect(boundaryText([boundaryFile(), boundaryFile({ file: 'composer.lock' })])).toBe('Inside a boundary: 2 files');
  });

  it('noemt een bestand met de reden en de grens', () => {
    expect(boundaryLine(boundaryFile())).toBe('database/migrations/001.sql: Migrations run on production (database/migrations/**)');
    expect(boundaryLine(boundaryFile({ reason: '' }))).toBe('database/migrations/001.sql (database/migrations/**)');
  });

  it('zegt hoe de worktree het bestand verandert', () => {
    expect(boundaryChange(boundaryFile({ uncommitted: true, committed: false }))).toBe('not committed yet');
    expect(boundaryChange(boundaryFile())).toBe('committed');
    expect(boundaryChange(boundaryFile({ uncommitted: true }))).toBe('committed, and changed again since');
  });

  it('neemt voor een merge alleen wat in eigen commits zit', () => {
    const files = [boundaryFile(), boundaryFile({ file: 'b.sql', uncommitted: true, committed: false })];

    expect(mergedBoundaryFiles(agentWorktree('one', { boundaries: files })).map((file) => file.file)).toEqual(['database/migrations/001.sql']);
    expect(mergedBoundaryFiles(undefined)).toEqual([]);
  });
});
