import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { worktree, createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY, worktreeList } from '../../testing/fake-backend';
import { WorktreesPage } from './worktrees-page';
import { WorktreeActions } from './worktree-actions';

describe('New agent from issue', () => {
  let backend: FakeBackend;

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  beforeEach(() => {
    backend = createFakeBackend();
    backend.worktrees.mockResolvedValue(worktreeList([worktree()]));
    backend.issueLinks.mockResolvedValue({ forgeUrl: 'https://codeberg.org/me/app/issues/{id}', trackers: [] });
    backend.issueDetails.mockResolvedValue({
      supported: true, found: true, number: 12, url: 'https://codeberg.org/me/app/issues/12', title: 'Retry on 503',
      body: 'It gives up too early.', state: 'open', author: 'ann',
    });
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
  });

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(WorktreesPage);
    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.textContent).not.toContain('Loading…'));
    await fixture.whenStable();

    return root;
  }

  async function answer(text: string): Promise<void> {

    await vi.waitFor(() => expect(document.querySelector<HTMLInputElement>('#prompt-input')).not.toBeNull());

    const input = document.querySelector<HTMLInputElement>('#prompt-input') as HTMLInputElement;

    input.value = text;
    input.dispatchEvent(new Event('input'));
    document.querySelector<HTMLFormElement>('form.prompt')?.dispatchEvent(new Event('submit', { cancelable: true }));
  }

  it('zet de titel en de beschrijving als opdracht in de dialoog, onder de naam issue-12', async () => {
    const root = await render();
    void TestBed.inject(WorktreeActions).newAgentFromIssue();

    await answer('#12');

    await vi.waitFor(() => expect(document.querySelector('.new-agent')).not.toBeNull());

    expect(backend.issueDetails).toHaveBeenCalledWith(REPOSITORY.root, 12);
    expect(document.querySelector<HTMLTextAreaElement>('.new-agent__task')?.value).toContain('Work on issue #12: Retry on 503');
    expect(document.querySelector<HTMLTextAreaElement>('.new-agent__task')?.value).toContain('It gives up too early.');
    expect(document.querySelector<HTMLInputElement>('.new-agent input.field__input')?.value).toBe('issue-12');
    expect(root).toBeTruthy();
  });

  it('meldt het als de issue niet te lezen is, en opent de dialoog niet', async () => {
    backend.issueDetails.mockResolvedValue({ supported: true, found: false, number: 0, url: '', title: '', body: '', state: '', author: '' });
    const root = await render();
    void TestBed.inject(WorktreeActions).newAgentFromIssue();

    await answer('99');

    await vi.waitFor(() => expect(root.textContent).toContain('Issue #99 could not be read'));
    expect(document.querySelector('.new-agent')).toBeNull();
  });

  it('weigert iets wat geen nummer is, zonder de forge te vragen', async () => {
    const root = await render();
    void TestBed.inject(WorktreeActions).newAgentFromIssue();

    await answer('twelve');

    await vi.waitFor(() => expect(root.textContent).toContain('That is not an issue number'));
    expect(backend.issueDetails).not.toHaveBeenCalled();
  });
});
