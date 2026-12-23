import { ApplicationRef, Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { IssueItem, RepositoryActivity } from '../../core/wails/backend';
import { agentWorktree, createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY, worktree, worktreeList } from '../../testing/fake-backend';
import { DossierIssues } from './dossier-issues';
import { assignedTo, assigneeText, belongsToIssue, issueAgent, matchesIssue, sortIssues } from './dossier-issues-text';
import { DossierOverview, DossierTarget } from './dossier-list';

function issue(number: number, overrides: Partial<IssueItem> = {}): IssueItem {

  return { number, url: `https://forge.example/team/app/issues/${number}`, title: `Issue ${number}`, author: 'ruben', comments: 0, updated: '2026-12-10T10:00:00Z', ...overrides };
}

function activity(overrides: Partial<RepositoryActivity> = {}): RepositoryActivity {

  return { supported: true, name: 'pull request', runs: [], issues: [], requests: [], reason: '', running: false, host: 'forge.example', hasToken: true, noIssues: false, ...overrides };
}

const QUIET: DossierOverview = { yourTurn: [], working: [] };

@Component({
  imports: [DossierIssues],
  template: '<app-dossier-issues [overview]="overview()" (opened)="opened.push($event)" />',
})
class Host {
  readonly overview = signal<DossierOverview>(QUIET);
  readonly opened: DossierTarget[] = [];
}

describe('DossierIssues', () => {
  let backend: FakeBackend;

  beforeEach(async () => {
    localStorage.removeItem('agent-ask-first');
    localStorage.setItem('agent-model', 'sonnet');
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
  });

  async function render(answer: RepositoryActivity): Promise<{ root: HTMLElement; host: Host }> {

    backend.repositoryActivity.mockResolvedValue(answer);

    const fixture = TestBed.createComponent(Host);
    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(backend.repositoryActivity).toHaveBeenCalled());
    await fixture.whenStable();

    return { root, host: fixture.componentInstance };
  }

  function button(root: ParentNode, label: string): HTMLButtonElement | undefined {

    return [...root.querySelectorAll<HTMLButtonElement>('button')].find((item) => item.textContent?.replace(/\s+/g, ' ').trim() === label || item.getAttribute('aria-label') === label);
  }

  function titles(root: HTMLElement): string[] {

    return [...root.querySelectorAll('.row__title')].map((title) => title.textContent?.trim() ?? '');
  }

  it('toont de open issues, de nieuwste eerst, met bij wie ze liggen en de reacties', async () => {
    const { root } = await render(activity({
      issues: [
        issue(4, { title: 'Old one', updated: '2026-11-01T10:00:00Z' }),
        issue(9, { title: 'Mine', updated: '2026-12-12T10:00:00Z', assignees: ['Sam'], comments: 3 }),
        issue(7, { title: 'For Anouk', assignees: ['anouk'] }),
      ],
    }));

    await vi.waitFor(() => expect(titles(root)).toEqual(['Mine', 'For Anouk', 'Old one']));
    expect(root.querySelector('.issues__count')?.textContent).toContain('3 on forge.example');
    await vi.waitFor(() => expect([...root.querySelectorAll('.row__who')].map((who) => who.textContent?.trim())).toEqual(['you', 'anouk', 'no one']));
    expect(backend.acrossRepository).toHaveBeenCalledWith('', REPOSITORY.root, false);
    expect(root.querySelector('.row__talk')?.textContent?.trim()).toBe('3');

    button(root, 'Assigned to me · 1')?.click();
    await vi.waitFor(() => expect(titles(root)).toEqual(['Mine']));

    button(root, 'All · 3')?.click();
    const filter = root.querySelector<HTMLInputElement>('.issues__filter') as HTMLInputElement;

    filter.value = '#4';
    filter.dispatchEvent(new Event('input'));
    await vi.waitFor(() => expect(titles(root)).toEqual(['Old one']));
  });

  it('start een agent op een issue, met de beschrijving als opdracht en issue-<nummer> als naam', async () => {
    const url = 'https://forge.example/team/app/issues/9';

    backend.issueDetails.mockResolvedValue({
      supported: true, found: true, number: 9, url, title: 'Retention per repository', body: 'Keep snapshots longer.', state: 'open', author: 'ruben', key: '', status: '', hidden: false,
    });

    const { root } = await render(activity({ issues: [issue(9, { title: 'Retention per repository' })] }));

    await vi.waitFor(() => expect(button(root, 'Start an agent on #9')).toBeDefined());
    button(root, 'Start an agent on #9')?.click();

    const task = await vi.waitFor(() => {
      const field = root.querySelector<HTMLTextAreaElement>('.launch__task') as HTMLTextAreaElement;

      expect(field.value).toContain('Keep snapshots longer.');

      return field;
    });

    expect(task.value).toContain('Work on issue #9: Retention per repository');
    expect(backend.issueDetails).toHaveBeenCalledWith(REPOSITORY.root, 9);
    expect(root.querySelector<HTMLInputElement>('.launch__name-input')?.value).toBe('issue-9');

    const where = root.querySelector<HTMLSelectElement>('.options__select') as HTMLSelectElement;

    where.value = 'none';
    where.dispatchEvent(new Event('change'));
    await vi.waitFor(() => expect(button(root, 'Start agent on #9')?.disabled).toBe(false));
    button(root, 'Start agent on #9')?.click();

    await vi.waitFor(() => expect(backend.createAgents).toHaveBeenCalledWith(REPOSITORY.root, expect.objectContaining({ name: 'issue-9', attempts: 1, task: task.value.trim(), model: 'sonnet' })));
    await vi.waitFor(() => expect(root.querySelector('app-issue-launch')).toBeNull());
  });

  it('start zonder beschrijving als de forge die niet geeft, en zegt dat', async () => {
    const { root } = await render(activity({ issues: [issue(5, { title: 'Tray icon' })], reason: 'unreachable' }));

    await vi.waitFor(() => expect(root.querySelector('.issues__stale')?.textContent).toContain('forge.example did not answer.'));
    button(root, 'Start an agent on #5')?.click();

    await vi.waitFor(() => expect(root.querySelector<HTMLTextAreaElement>('.launch__task')?.value).toBe('Work on issue #5: Tray icon\n\nIssue: https://forge.example/team/app/issues/5'));
    expect(root.querySelector('.launch__note')?.textContent).toContain('did not give the description');

    button(root, 'Cancel')?.click();
    await vi.waitFor(() => expect(root.querySelector('app-issue-launch')).toBeNull());
  });

  it('houdt "Assigned to me" bij een verversing van de lijst, zonder opnieuw te vragen wie de gebruiker is', async () => {
    const { root } = await render(activity({ issues: [issue(9, { assignees: ['Sam'] }), issue(7)] }));

    await vi.waitFor(() => expect(button(root, 'Assigned to me · 1')).toBeDefined());
    expect(backend.acrossRepository).toHaveBeenCalledTimes(1);

    backend.emitForgeChanged(REPOSITORY.root);
    await vi.waitFor(() => expect(backend.repositoryActivity.mock.calls.length).toBeGreaterThan(1));
    await TestBed.inject(ApplicationRef).whenStable();

    expect(backend.acrossRepository).toHaveBeenCalledTimes(1);
    expect(button(root, 'Assigned to me · 1')).toBeDefined();
  });

  it('vraagt na een mislukte poging bij de volgende verversing opnieuw wie de gebruiker is', async () => {
    backend.acrossRepository.mockRejectedValueOnce(new Error('forge is weg'));

    const { root } = await render(activity({ issues: [issue(9, { assignees: ['Sam'] })] }));

    await vi.waitFor(() => expect(backend.acrossRepository).toHaveBeenCalledTimes(1));
    await TestBed.inject(ApplicationRef).whenStable();
    expect(button(root, 'Assigned to me · 1')).toBeUndefined();

    backend.emitForgeChanged(REPOSITORY.root);
    await vi.waitFor(() => expect(button(root, 'Assigned to me · 1')).toBeDefined());
    expect(backend.acrossRepository).toHaveBeenCalledTimes(2);
  });

  it('sluit het vak van een issue als de repository wisselt: hetzelfde nummer is daar een ander issue', async () => {
    const { root } = await render(activity({ issues: [issue(9)] }));

    await vi.waitFor(() => expect(button(root, 'Start an agent on #9')).toBeDefined());
    button(root, 'Start an agent on #9')?.click();
    await vi.waitFor(() => expect(root.querySelector('app-issue-launch')).not.toBeNull());

    backend.openRepository.mockResolvedValue({ ...REPOSITORY, root: 'C:\\projects\\other', name: 'other' });
    await TestBed.inject(RepositoryStore).open('C:\\projects\\other');

    await vi.waitFor(() => expect(root.querySelector('app-issue-launch')).toBeNull());
  });

  it('opent het dossier van een agent die op je wacht, en de cockpit van een agent die er staat', async () => {
    const review = agentWorktree('issue-3');
    const idle = agentWorktree('issue-8', { ahead: 0 });

    backend.worktrees.mockResolvedValue(worktreeList([worktree(), review, idle]));
    await TestBed.inject(WorktreeStore).load(true);

    const { root, host } = await render(activity({ issues: [issue(3), issue(8)] }));
    const target = { route: '/dossiers/review', worktree: review.path };

    host.overview.set({
      yourTurn: [{ id: 'r', kind: 'review', title: '', detail: '', note: '', noteTone: 'muted', steps: [], since: null, target }],
      working: [],
    });

    await vi.waitFor(() => expect(root.querySelector('.chip')?.textContent).toBe('Waiting for your review'));
    button(root, 'Open the dossier of #3')?.click();
    button(root, 'Open the agent of #8')?.click();
    expect(host.opened).toEqual([target, { route: '/worktrees', worktree: idle.path }]);
  });

  it('wijst naar een token als de forge de app niet binnenlaat', async () => {
    const { root } = await render(activity({ supported: false, reason: 'no-access' }));
    const router = TestBed.inject(Router);
    const navigate = vi.spyOn(router, 'navigate').mockResolvedValue(true);

    await vi.waitFor(() => expect(root.querySelector('.issues__state')?.textContent).toContain('did not let the app read its issues'));
    button(root, 'Add a token under Credentials')?.click();
    expect(navigate).toHaveBeenCalledWith(['/settings'], { queryParams: { section: 'forges' } });
  });

  it('is er niet zonder forge, en niet bij een forge zonder issues', async () => {
    const { root } = await render(activity({ supported: false, reason: 'no-forge' }));

    expect(root.querySelector('.issues')).toBeNull();
  });
});

describe('dossier-issues-text', () => {
  it('sorteert, filtert en zegt bij wie een issue ligt', () => {
    expect(sortIssues([issue(1, { updated: 'nooit' }), issue(2, { updated: '2026-12-01T00:00:00Z' })]).map((item) => item.number)).toEqual([2, 1]);
    expect(matchesIssue(issue(1204, { title: 'Snapshots' }), '#120')).toBe(true);
    expect(matchesIssue(issue(1204, { title: 'Snapshots' }), 'snap')).toBe(true);
    expect(matchesIssue(issue(1204, { author: 'anouk' }), 'Anouk')).toBe(true);
    expect(matchesIssue(issue(1204), 'tray')).toBe(false);
    expect(assignedTo(issue(1, { assignees: ['Martijn'] }), 'martijn')).toBe(true);
    expect(assignedTo(issue(1, { assignees: ['Martijn'] }), '')).toBe(false);
    expect(assigneeText(issue(1, { assignees: ['anouk', 'Martijn'] }), 'martijn')).toBe('you, anouk');
  });

  it('vindt de agent van een issue aan zijn naam, ook bij pogingen', () => {
    expect(belongsToIssue(agentWorktree('issue-12'), 12)).toBe(true);
    expect(belongsToIssue(agentWorktree('issue-12-2'), 12)).toBe(true);
    expect(belongsToIssue(agentWorktree('issue-120'), 12)).toBe(false);

    const working = agentWorktree('issue-12-2');
    const agent = {
      id: 'a', name: 'issue-12-2', label: 'Working', detail: '', tone: 'accent' as const, since: null, worktree: working.path, plan: ['Read', 'Fix', 'Test'], step: 2, commits: 0, changed: 0,
    };

    expect(issueAgent(12, [worktree(), working], { yourTurn: [], working: [agent] })).toEqual({ kind: 'working', agent, text: 'Agent · step 2 of 3' });
    expect(issueAgent(13, [worktree(), working], { yourTurn: [], working: [agent] })).toEqual({ kind: 'none' });
  });
});
