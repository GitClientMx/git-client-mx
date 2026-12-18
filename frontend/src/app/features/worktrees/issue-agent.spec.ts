import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { worktree, createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY, worktreeList } from '../../testing/fake-backend';
import { lastErrorText } from '../../testing/toasts';
import { WorktreesPage } from './worktrees-page';
import { AgentLaunchActions } from './agent-launch-actions';

describe('New agent from issue', () => {
  let backend: FakeBackend;

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  beforeEach(() => {
    backend = createFakeBackend();
    backend.worktrees.mockResolvedValue(worktreeList([worktree()]));
    backend.issueLinks.mockResolvedValue({ forgeUrl: 'https://codeberg.org/me/app/issues/{id}', trackers: [] });
    backend.issueDetails.mockResolvedValue({
      supported: true, found: true, number: 12, url: 'https://codeberg.org/me/app/issues/12', title: 'Retry on 503',
      body: 'It gives up too early.', state: 'open', author: 'ann', key: '', status: '', hidden: false,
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
    void TestBed.inject(AgentLaunchActions).newAgentFromIssue();

    await answer('#12');

    await vi.waitFor(() => expect(document.querySelector('.new-agent')).not.toBeNull());

    expect(backend.issueDetails).toHaveBeenCalledWith(REPOSITORY.root, 12);
    expect(document.querySelector<HTMLTextAreaElement>('.new-agent__task')?.value).toContain('Work on issue #12: Retry on 503');
    expect(document.querySelector<HTMLTextAreaElement>('.new-agent__task')?.value).toContain('It gives up too early.');
    expect(document.querySelector<HTMLInputElement>('.new-agent #new-agent-name')?.value).toBe('issue-12');
    expect(root).toBeTruthy();
  });

  it('toont de issue als kaartje bovenaan, met Open issue naar de forge', async () => {
    await render();
    void TestBed.inject(AgentLaunchActions).newAgentFromIssue();

    await answer('12');

    await vi.waitFor(() => expect(document.querySelector('.new-agent__issue')).not.toBeNull());

    const card = document.querySelector('.new-agent__issue') as HTMLElement;

    expect(card.querySelector('.new-agent__state')?.textContent).toBe('Open');
    expect(card.querySelector('.new-agent__issue-title')?.textContent?.replace(/\s+/g, ' ').trim()).toBe('#12 Retry on 503');

    const open = [...card.querySelectorAll('button')].find((button) => button.textContent?.trim() === 'Open issue ↗') as HTMLButtonElement;

    open.click();
    expect(backend.openUrl).toHaveBeenCalledWith('https://codeberg.org/me/app/issues/12');
    // Het kaartje vervangt de opdracht niet: die blijft zoals issueTask hem maakt.
    expect(document.querySelector<HTMLTextAreaElement>('.new-agent__task')?.value).toContain('Issue: https://codeberg.org/me/app/issues/12');
    expect(document.querySelector('form.new-agent')).not.toBeNull();
  });

  it('meldt het als de issue niet te lezen is, en opent de dialoog niet', async () => {
    backend.issueDetails.mockResolvedValue({ supported: true, found: false, number: 0, url: '', title: '', body: '', state: '', author: '', key: '', status: '', hidden: false });
    await render();
    void TestBed.inject(AgentLaunchActions).newAgentFromIssue();

    await answer('99');

    await vi.waitFor(() => expect(lastErrorText()).toContain('Issue #99 could not be read'));
    expect(document.querySelector('.new-agent')).toBeNull();
  });

  it('leest PROJ-45 bij de tracker met een API-koppeling en zet de sleutel in de opdracht', async () => {
    backend.issueLinks.mockResolvedValue({
      forgeUrl: 'https://codeberg.org/me/app/issues/{id}',
      trackers: [{ prefix: 'PROJ', url: 'https://jira.example/browse/{id}', kind: 'jira-dc', base: 'https://jira.example', email: '', allowPrivate: false, key: '', hasKey: true }],
    });
    backend.trackerDetails.mockResolvedValue({
      supported: true, found: true, number: 0, url: 'https://jira.example/browse/PROJ-45', title: 'Fix the login', body: 'Details here.', state: 'open', author: '',
      key: 'PROJ-45', status: 'In Progress', hidden: false,
    });
    await render();
    void TestBed.inject(AgentLaunchActions).newAgentFromIssue();

    await answer('proj-45');

    await vi.waitFor(() => expect(document.querySelector('.new-agent')).not.toBeNull());

    expect(backend.trackerDetails).toHaveBeenCalledWith(REPOSITORY.root, 'PROJ-45');
    expect(backend.issueDetails).not.toHaveBeenCalled();
    expect(document.querySelector<HTMLTextAreaElement>('.new-agent__task')?.value).toContain('Work on issue PROJ-45: Fix the login');
    expect(document.querySelector<HTMLInputElement>('.new-agent #new-agent-name')?.value).toBe('issue-proj-45');
  });

  it('meldt dat de tracker de sleutel weigerde, en opent de dialoog niet', async () => {
    backend.issueLinks.mockResolvedValue({
      forgeUrl: '',
      trackers: [{ prefix: 'PROJ', url: 'https://jira.example/browse/{id}', kind: 'linear', base: '', email: '', allowPrivate: false, key: '', hasKey: true }],
    });
    backend.trackerDetails.mockRejectedValue(new AppError('forge_no_access', ''));
    await render();
    void TestBed.inject(AgentLaunchActions).newAgentFromIssue();

    await answer('PROJ-45');

    await vi.waitFor(() => expect(lastErrorText()).toContain('Issue PROJ-45 could not be read'));
    expect(document.querySelector('.new-agent')).toBeNull();
  });

  it('weigert iets wat geen nummer is, zonder de forge te vragen', async () => {
    await render();
    void TestBed.inject(AgentLaunchActions).newAgentFromIssue();

    await answer('twelve');

    await vi.waitFor(() => expect(lastErrorText()).toContain('That is not an issue number'));
    expect(backend.issueDetails).not.toHaveBeenCalled();
  });
});
