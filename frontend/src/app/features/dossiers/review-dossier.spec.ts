import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { ChangeKind, QueueState, ReadEntry, ReadGroup } from '../../core/wails/backend';
import { TWO_HUNKS } from '../../testing/diff-fixture';
import {
  agentWorktree,
  createFakeBackend,
  FakeBackend,
  localStatus,
  localThread,
  mergeQueueList,
  provideFakeBackend,
  queueItem,
  REPOSITORY,
  worktree,
  worktreeList,
} from '../../testing/fake-backend';
import { ReviewComments } from '../review/review-comments';
import { ReviewDossier } from './review-dossier';

const PATH = `${REPOSITORY.root}\\.claude\\worktrees\\rate-limit`;

function entry(path: string, group: ReadGroup, overrides: Partial<ReadEntry> = {}): ReadEntry {

  return { path, origPath: '', change: ChangeKind.ChangeModified, group, added: 8, deleted: 1, binary: false, blob: 'a'.repeat(40), read: false, changed: false, ...overrides };
}

describe('ReviewDossier', () => {
  let backend: FakeBackend;

  beforeEach(async () => {
    backend = createFakeBackend();
    backend.worktrees.mockResolvedValue(worktreeList([worktree(), agentWorktree('rate-limit', { ahead: 2 })]));
    backend.worktreeFiles.mockResolvedValue([
      { path: 'src/rate-limit.ts', origPath: '', change: ChangeKind.ChangeAdded, lines: null },
      { path: 'src/server.ts', origPath: '', change: ChangeKind.ChangeModified, lines: null },
    ]);
    backend.readOrderOfRange.mockResolvedValue({
      entries: [entry('src/rate-limit.ts', ReadGroup.ReadProduction, { read: true }), entry('src/server.ts', ReadGroup.ReadProduction)],
      unread: 1,
    });
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
  });

  async function render(path: string | null = PATH): Promise<HTMLElement> {

    const fixture = TestBed.createComponent(ReviewDossier);

    fixture.componentRef.setInput('worktree', path);
    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  /** De tekst van elk element, zonder extra witruimte. */
  function text(root: ParentNode, selector: string): string[] {

    return [...root.querySelectorAll(selector)].map((el) => el.textContent?.trim().replace(/\s+/g, ' ') ?? '');
  }

  it('toont de vijf vlakken: titel en stappen, leesvolgorde, bewijs en de beslissing', async () => {
    const root = await render();

    await vi.waitFor(() => expect(text(root, '.file__path')).toEqual(['src/rate-limit.ts', 'src/server.ts']));

    expect(root.querySelector('h1')?.textContent).toContain('Review rate-limit');
    expect(root.querySelector('[aria-current="step"]')?.textContent).toContain('You review');
    expect(root.querySelector('.order__count')?.textContent?.trim()).toBe('1 of 2 read');
    expect(root.querySelector('.asked')?.textContent).toContain('Add rate limiting to the login');
    expect(text(root, 'app-evidence-card .heading')).toEqual(['Merges cleanly into main', 'Not tested yet', 'What the agent reported']);
    expect(root.querySelector('.decision__text')?.textContent?.trim()).toBe('1 file left to read');
    expect(text(root, '.decision button')).toEqual(['Remove…', 'Add to merge queue', 'Merge into main…']);
  });

  it('vinkt het gekozen bestand af en gaat door naar het volgende ongelezen bestand', async () => {
    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('.file--current .file__path')?.textContent).toBe('src/rate-limit.ts'));
    (root.querySelectorAll<HTMLButtonElement>('.file__name')[1]).click();
    await vi.waitFor(() => expect(root.querySelector('.file--current .file__path')?.textContent).toBe('src/server.ts'));

    const mark = [...root.querySelectorAll<HTMLButtonElement>('.material__bar button')].find((b) => b.textContent?.includes('Mark as read'));

    mark?.click();

    await vi.waitFor(() => expect(root.querySelector('.order__count')?.textContent?.trim()).toBe('2 of 2 read'));
    expect(backend.setFileRead).toHaveBeenCalledWith(REPOSITORY.root, 'agent/rate-limit', 'src/server.ts', 'a'.repeat(40), true);
    expect(root.querySelector('.decision__text')?.textContent?.trim()).toBe('Everything read');
  });

  it('laat een branch in de wachtrij landen, en terugsturen als de tests faalden', async () => {
    backend.mergeQueue.mockResolvedValue(mergeQueueList([queueItem('rate-limit', { state: QueueState.QueueFailed })]));

    const root = await render();

    await vi.waitFor(() => expect(text(root, '.decision button')).toEqual(['Reject…', 'Send back to rate-limit', 'Land in main…']));
    expect(root.querySelector<HTMLButtonElement>('.decision .button--primary')?.disabled).toBe(true);
    expect(root.querySelector('[aria-current="step"]')?.textContent).toContain('Tested');
  });

  it('toont opmerkingen van jou en van Claude als rij onder hun regel, en de ronde-vergelijking op een knop', async () => {
    backend.localReviewThreads.mockResolvedValue([
      { id: 't1', path: 'src/rate-limit.ts', line: 1, endLine: 0, side: 'new', code: '', commit: '', body: 'Why a map here?', created: new Date(), sent: new Date(0), manual: '', replies: [] },
    ]);
    backend.localReviewStatuses.mockResolvedValue([{ id: 't1', state: 'open', auto: 'open', manual: false, commit: '', subject: '', reason: '' }]);

    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('.file--current .file__path')?.textContent).toBe('src/rate-limit.ts'));
    expect(backend.localReviewThreads).toHaveBeenCalledWith(REPOSITORY.root, 'agent/rate-limit');
    expect(root.querySelector('.material__round')).toBeNull();

    const round = [...root.querySelectorAll<HTMLButtonElement>('.material__bar button')].find((b) => b.textContent?.includes('Changed since last round'));

    round?.click();

    await vi.waitFor(() => expect(backend.roundDiff).toHaveBeenCalledWith(REPOSITORY.root, PATH));
    expect(root.querySelector('.material__round')).not.toBeNull();
  });

  it('schrijft commentaar met de + in de diff, en opent een eigen opmerking in de composer', async () => {
    // jsdom rekent geen layout uit; zonder hoogte tekent virtual scroll geen enkele rij.
    vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(600);
    backend.worktreeDiff.mockResolvedValue({ ...TWO_HUNKS, oldPath: 'src/rate-limit.ts', newPath: 'src/rate-limit.ts' });
    backend.localReviewThreads.mockResolvedValue([localThread({ path: 'src/rate-limit.ts', line: 21, body: 'Why a new line?' })]);
    backend.localReviewStatuses.mockResolvedValue([localStatus()]);

    try {
      const root = await render();

      await vi.waitFor(() => expect(root.querySelector('[data-line="1:1"] [data-comment]')).not.toBeNull());
      root.querySelector<HTMLElement>('[data-line="1:1"] [data-comment]')?.click();

      await vi.waitFor(() => expect(root.querySelector('app-review-composer .composer__title')?.textContent).toContain('src/rate-limit.ts, line 21'));
      expect(root.querySelector('app-review-composer textarea')).not.toBeNull();

      // De opmerking onder regel 21 aanklikken: de composer toont dat gesprek in plaats van het nieuwe commentaar.
      await vi.waitFor(() => expect(root.querySelector('[data-note="thread:t1"]')).not.toBeNull());
      root.querySelector<HTMLElement>('[data-note="thread:t1"]')?.click();

      await vi.waitFor(() => expect(root.querySelector('app-review-composer .composer__body')?.textContent).toBe('Why a new line?'));
      expect(root.querySelector('app-review-composer textarea')).toBeNull();
    } finally {
      TestBed.inject(ReviewComments).close();
      vi.restoreAllMocks();
    }
  });

  it('zegt het als de agent er niet meer is', async () => {
    const root = await render(`${REPOSITORY.root}\\.claude\\worktrees\\gone`);

    await vi.waitFor(() => expect(root.querySelector('.gone')?.textContent).toContain('This agent is gone.'));
  });
});
