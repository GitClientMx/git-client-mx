import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { TWO_HUNKS } from '../../testing/diff-fixture';
import { createFakeBackend, FakeBackend, localThread, provideFakeBackend, REPOSITORY, requestAbilities, requestInfo } from '../../testing/fake-backend';
import { lastErrorText, lastSuccessText } from '../../testing/toasts';
import { LocalReview } from '../review/local-review';
import { ReviewComments } from '../review/review-comments';

@Component({ selector: 'app-host', imports: [LocalReview], template: '<app-local-review branch="agent/one" path="/work/one" />' })
class Host {}

const OPEN = requestInfo({
  supported: true,
  found: true,
  number: 7,
  title: 'Add retries',
  state: 'open',
  head: 'agent/one',
  base: 'main',
  headSha: 'abc1234567',
  where: 'codeberg.org/team/app',
});

describe('Posting a line comment to the forge', () => {
  let backend: FakeBackend;

  beforeEach(async () => {
    backend = createFakeBackend();
    backend.pullRequestStatus.mockResolvedValue(OPEN);
    backend.requestAbilities.mockResolvedValue(requestAbilities({ supported: true, hasToken: true, comment: true, lineComment: true }));
    backend.localReviewThreads.mockResolvedValue([localThread({ body: 'Why not a loop?' })]);
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  async function render(): Promise<HTMLElement> {

    const fixture = TestBed.createComponent(Host);

    await fixture.whenStable();

    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.querySelector('.local__list')).not.toBeNull());

    return root;
  }

  function button(scope: ParentNode, label: string): HTMLButtonElement {

    const found = [...scope.querySelectorAll('button')].find((candidate) => candidate.textContent?.trim() === label);

    if (found === undefined) {
      throw new Error(`No button ${label}`);
    }

    return found;
  }

  const dialog = (): HTMLElement => (document.querySelector('.cdk-overlay-container') ?? document.body);

  /** Post to the forge… staat in het menu ⋯ van het gesprek (canvas D49). */
  async function openForge(root: HTMLElement): Promise<void> {

    root.querySelector<HTMLButtonElement>('[aria-label^="More for"]')?.click();
    await vi.waitFor(() => expect(dialog().querySelector('.menu')).not.toBeNull());
    button(dialog(), 'Post to the forge…').click();
  }

  it('zet een lokaal gesprek op de forge na een bevestiging met bestand, regel en request, met de tekst al ingevuld', async () => {
    const root = await render();

    await openForge(root);
    await vi.waitFor(() => expect(dialog().querySelector('.dialog__message')?.textContent).toBeTruthy());

    expect(dialog().querySelector('.dialog__message')?.textContent).toContain('internal/a.go, line 12 of pull request #7 "Add retries" on codeberg.org/team/app');
    expect((dialog().querySelector('textarea') as HTMLTextAreaElement).value).toBe('Why not a loop?');
    expect(backend.commentOnLine).not.toHaveBeenCalled();

    button(dialog(), 'Post comment').click();

    await vi.waitFor(() => expect(backend.commentOnLine).toHaveBeenCalledWith(REPOSITORY.root, 7, 'internal/a.go', 12, 0, 'new', 'Why not a loop?', 'abc1234567'));
    await vi.waitFor(() => expect(lastSuccessText()).toContain('Posted your comment on internal/a.go'));
  });

  it('zegt dat er nog geen request is, zonder iets te vragen', async () => {
    backend.pullRequestStatus.mockResolvedValue({ ...OPEN, found: false });
    const root = await render();

    await openForge(root);

    await vi.waitFor(() => expect(lastErrorText()).toContain('There is no pull request for agent/one yet'));
    expect(backend.commentOnLine).not.toHaveBeenCalled();
  });

  it('zegt dat de forge het niet kan, zonder iets te vragen', async () => {
    backend.requestAbilities.mockResolvedValue(requestAbilities({ supported: true, hasToken: true, lineComment: false }));
    const root = await render();

    await openForge(root);

    await vi.waitFor(() => expect(lastErrorText()).toContain('cannot take a comment on a line'));
    expect(backend.commentOnLine).not.toHaveBeenCalled();
  });

  it('toont de reden van de forge als de regel niet in de diff staat', async () => {
    backend.commentOnLine.mockRejectedValue(new AppError('forge_rejected', 'The forge says: position is not part of the diff'));
    const root = await render();

    await openForge(root);
    await vi.waitFor(() => expect(dialog().querySelector('.dialog__message')?.textContent).toBeTruthy());
    button(dialog(), 'Post comment').click();

    await vi.waitFor(() => expect(lastErrorText()).toContain('position is not part of the diff'));
  });
});

describe('The Compare menu', () => {
  let backend: FakeBackend;

  beforeEach(async () => {
    backend = createFakeBackend();
    backend.pullRequestStatus.mockResolvedValue(OPEN);
    backend.requestAbilities.mockResolvedValue(requestAbilities({ supported: true, hasToken: true, comment: true, lineComment: true }));
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  it('biedt naast de lokale reactie een reactie op de pull request aan, en vraagt eerst een bevestiging', async () => {
    const reviews = TestBed.inject(ReviewComments);
    const actions = reviews.actions('agent/one', 'a.go', TWO_HUNKS, { old: null, new: { start: 21, end: 21 }, functionLine: '' });

    expect(actions.map((action) => action.label)).toEqual(['Comment on this line…', 'Comment on the pull request…']);

    actions[1].run();
    await vi.waitFor(() => expect(document.querySelector('.cdk-overlay-container .dialog__message')?.textContent).toContain('a.go, line 21 of pull request #7'));

    expect(backend.commentOnLine).not.toHaveBeenCalled();
  });
});
