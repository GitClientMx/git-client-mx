import { Clipboard } from '@angular/cdk/clipboard';
import { ApplicationRef } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { ActivatedRoute, convertToParamMap, provideRouter, Router } from '@angular/router';
import { of } from 'rxjs';

import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { RepositoryActivity } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { lastErrorText } from '../../testing/toasts';
import { RepositoryPage } from './repository-page';

const FAILED = 'abcdef1234567';
const PASSED = '1234567abcdef';

function activity(extra: Partial<RepositoryActivity> = {}): RepositoryActivity {

  return {
    supported: true,
    name: 'pull request',
    runs: [
      { name: 'ci', title: 'Build and test', branch: 'main', sha: FAILED, event: 'push', state: 'failed', url: 'https://forge/run/2', started: '2026-11-23T10:00:00Z' },
      { name: 'ci', title: 'Release 1.0', branch: 'main', sha: PASSED, event: 'push', state: 'passed', url: 'https://forge/run/1', started: '2026-11-23T09:00:00Z' },
    ],
    issues: [{ number: 7, url: 'https://forge/issues/7', title: 'Crash on start', author: 'ada', comments: 2, updated: '' }],
    requests: [{ number: 12, url: 'https://forge/pulls/12', title: 'Add tab', author: 'bob', draft: true, head: 'feature', base: 'main', updated: '' }],
    reason: '',
    running: false,
    host: 'forge.example',
    hasToken: true,
    noIssues: false,
    ...extra,
  };
}

const DETAILS = {
  supported: true, found: true, number: 7, url: 'https://forge/issues/7', title: 'Crash on start', body: 'It crashes when **offline**.', state: 'open', author: 'ada',
  key: '', status: '', hidden: false,
};

describe('RepositoryPage', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    localStorage.clear();
    backend = createFakeBackend();
    backend.repositoryActivity.mockResolvedValue(activity());
    backend.issueDetails.mockResolvedValue(DETAILS);
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
  });

  afterEach(() => {
    localStorage.clear();
    document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = ''));
  });

  async function open(): Promise<void> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    TestBed.tick();
  }

  async function render(): Promise<HTMLElement> {

    await open();

    const fixture = TestBed.createComponent(RepositoryPage);
    const root = fixture.nativeElement as HTMLElement;

    fixture.autoDetectChanges();
    await vi.waitFor(() => expect(root.querySelector('.row')).not.toBeNull());
    await fixture.whenStable();

    return root;
  }

  async function stable(): Promise<void> {

    await TestBed.inject(ApplicationRef).whenStable();
  }

  function texts(root: ParentNode, selector: string): string[] {

    return [...root.querySelectorAll(selector)].map((element) => element.textContent?.replace(/\s+/g, ' ').trim() ?? '');
  }

  function button(root: ParentNode, text: string): HTMLButtonElement {

    const found = [...root.querySelectorAll<HTMLButtonElement>('button')].find((candidate) => candidate.textContent?.replace(/\s+/g, ' ').trim().includes(text));

    if (found === undefined) {
      throw new Error(`geen knop ${text}`);
    }

    return found;
  }

  function aside(root: HTMLElement): HTMLElement {

    return root.querySelector('app-repository-aside') as HTMLElement;
  }

  it('zegt in de kop hoe het met main staat en wat er open is, met CI per branch', async () => {
    const root = await render();

    expect(texts(root, 'header .head__title')).toEqual(['demo on forge.example']);
    expect(texts(root, '.head__summary')[0]).toBe('main is red: ci failed on abcdef1 · 1 open issue · 1 open pull request');
    expect(root.querySelector('.head__state--failed')).not.toBeNull();
    expect(texts(root, '.chip--ok')).toEqual(['✓ Token']);
    expect(texts(root, '.lane__ref')).toEqual(['main']);
    expect(texts(root, '.lane__text')[0]).toContain('ci ✕ · abcdef1');
  });

  it('noemt geen lege branchnaam als er geen main of master is', async () => {
    backend.branches.mockResolvedValue({ branches: [], tags: [], remotes: [] });
    const root = await render();

    expect(texts(root, '.head__summary')[0]).toContain('No runs yet');
    expect(backend.branches).toHaveBeenCalledWith(REPOSITORY.root);
  });

  it('zet van een mislukte run de log van de forge als opdracht in New agent', async () => {
    backend.commitCiFailure.mockResolvedValue({
      branch: 'main', commit: FAILED, job: 'test', url: 'https://forge/job/9', hasLog: true, prompt: 'Git Client MX CI: FAIL TestThing',
    });

    const root = await render();

    button(root, 'Build and test').click();
    await stable();
    button(aside(root), 'Fix with a new agent…').click();

    await vi.waitFor(async () => {
      await stable();
      expect(document.querySelector<HTMLTextAreaElement>('#new-agent-task')?.value).toBe('Git Client MX CI: FAIL TestThing');
    });
    expect(backend.commitCiFailure).toHaveBeenCalledWith(REPOSITORY.root, FAILED, 'main');
    expect(document.querySelector<HTMLInputElement>('#new-agent-name')?.value).toBe('fix-ci-abcdef1');
    expect(texts(document, '.new-agent__issue')[0]).toContain('test the end of its log is in the task');

    button(document, 'Open job').click();
    expect(backend.openUrl).toHaveBeenCalledWith('https://forge/job/9');
    button(document, 'Cancel').click();
  });

  it('meldt dat de forge geen mislukte job kent, en opent dan geen dialoog', async () => {
    backend.commitCiFailure.mockRejectedValue(new AppError('no_ci_failure', ''));

    const root = await render();

    button(root, 'Build and test').click();
    await stable();
    button(aside(root), 'Fix with a new agent…').click();

    await vi.waitFor(() => expect(lastErrorText()).toContain('no failed CI job'));
    expect(document.querySelector('#new-agent-task')).toBeNull();
  });

  it('biedt geen agent aan bij een geslaagde run', async () => {
    const root = await render();

    button(root, 'Release 1.0').click();
    await stable();

    expect(texts(aside(root), '.actions button').join(' ')).not.toContain('Fix with a new agent');
  });

  it('toont de issues, de pull requests en de runs per commit, en wisselt naar één soort', async () => {
    const root = await render();

    expect(texts(root, '.row__title')).toEqual(['Crash on start', 'Add tab Draft', 'Build and test', 'Release 1.0']);
    expect(texts(root, '.row .tag--failed')).toEqual(['✕ ci']);
    expect(texts(root, '.list .view-switch__option')).toEqual(['Everything', 'Issues 1', 'Pull requests 1', 'Runs 2']);

    button(root, 'Runs 2').click();
    await stable();
    expect(texts(root, '.row__title')).toEqual(['Build and test', 'Release 1.0']);
    expect(localStorage.getItem('repository-view')).toBe('runs');

    // Alleen de commits met een mislukte run.
    button(root, 'Only failed · 1').click();
    await stable();
    expect(texts(root, '.row__title')).toEqual(['Build and test']);
  });

  it('laat issues weg bij een forge zonder issuetracker, en zegt dat', async () => {

    localStorage.setItem('repository-view', 'issues');
    backend.repositoryActivity.mockResolvedValue(activity({ noIssues: true, issues: [], host: 'bitbucket.org' }));
    const root = await render();

    expect(texts(root, '.section__empty')).toContain('Bitbucket has no issue tracker.');
    expect(root.querySelector('#issues-heading')).toBeNull();
    expect(root.querySelector('#requests-heading')).not.toBeNull();
    expect(root.textContent).not.toContain('New issue');
    expect(texts(root, '.head__summary')[0]).not.toContain('issue');
  });

  it('heet op GitLab merge request', async () => {
    backend.repositoryActivity.mockResolvedValue(activity({ name: 'merge request' }));
    const root = await render();

    expect(texts(root, '.head button')).toContain('New merge request…');
    expect(texts(root, '.list .view-switch__option')).toContain('Merge requests 1');
  });

  describe('Een issue', () => {

    it('staat rechts als dossier, met de beschrijving vers van de forge en de commits die ernaar verwijzen', async () => {
      backend.log.mockResolvedValue({
        entries: [
          { hash: 'f'.repeat(40), parents: [], authorName: 'ada', authorEmail: '', authorTime: new Date(), subject: 'Fix the crash (#7)', refs: [], graph: null, origin: null },
          { hash: 'e'.repeat(40), parents: [], authorName: 'ada', authorEmail: '', authorTime: new Date(), subject: 'Unrelated #70', refs: [], graph: null, origin: null },
        ],
        hasMore: false,
        graph: false,
      } as never);
      const root = await render();

      await vi.waitFor(() => expect(aside(root).querySelector('app-markdown')?.textContent).toContain('It crashes when offline.'));
      expect(texts(aside(root), '.head__title')).toEqual(['Crash on start #7']);
      expect(texts(aside(root), '.head__summary')).toEqual(['Open · by ada · 2 comments']);
      expect(aside(root).querySelector('app-markdown strong')?.textContent).toBe('offline');
      expect(backend.issueDetails).toHaveBeenCalledWith(REPOSITORY.root, 7);
      expect(backend.log).toHaveBeenCalledWith(REPOSITORY.root, expect.objectContaining({ all: true, text: '#7' }), 0, 20);
      expect(texts(aside(root), '.line')).toEqual(['Mentioned in fffffff Fix the crash (#7)']);
      expect(backend.openUrl).not.toHaveBeenCalled();

      button(aside(root), 'Open on the forge').click();
      expect(backend.openUrl).toHaveBeenCalledWith('https://forge/issues/7');
    });

    it('zet er een agent op: New agent opent met de issue als opdracht', async () => {
      const root = await render();

      await vi.waitFor(() => expect(button(aside(root), 'New agent on #7').disabled).toBe(false));
      button(aside(root), 'New agent on #7').click();

      await vi.waitFor(async () => {
        await stable();
        expect(document.querySelector('.new-agent__task')).not.toBeNull();
      });
      expect(document.querySelector<HTMLTextAreaElement>('.new-agent__task')?.value).toContain('Work on issue #7: Crash on start');
      expect(document.querySelector<HTMLTextAreaElement>('.new-agent__task')?.value).toContain('It crashes when **offline**.');
      expect(document.querySelector<HTMLInputElement>('.new-agent #new-agent-name')?.value).toBe('issue-7');
      expect(document.querySelector('.new-agent__issue-title')?.textContent?.replace(/\s+/g, ' ').trim()).toBe('#7 Crash on start');
    });

    it('sluit met een reactie, en zegt het', async () => {
      const root = await render();

      button(aside(root), 'Close issue').click();
      await vi.waitFor(async () => {
        await stable();
        expect(document.querySelector('#issue-close-comment')).not.toBeNull();
      });

      const comment = document.querySelector('#issue-close-comment') as HTMLTextAreaElement;
      comment.value = '  Fixed in 1a2b3c4. ';
      comment.dispatchEvent(new Event('input'));
      await stable();
      (document.querySelector('form button[type=submit]') as HTMLButtonElement).click();

      await vi.waitFor(() => expect(backend.closeIssue).toHaveBeenCalledWith(REPOSITORY.root, 7, 'Fixed in 1a2b3c4.'));
      await vi.waitFor(() => expect(texts(root, '.note--ok')[0]).toContain('Closed issue #7.'));
      expect(backend.repositoryActivity).toHaveBeenCalledTimes(2);
    });

    it('reageert op een issue, en zegt het', async () => {
      const root = await render();

      button(aside(root), 'Comment').click();
      await vi.waitFor(async () => {
        await stable();
        expect(document.querySelector('#issue-comment-text')).not.toBeNull();
      });

      // Zonder tekst valt er niets te plaatsen.
      expect((document.querySelector('form button[type=submit]') as HTMLButtonElement).disabled).toBe(true);

      const text = document.querySelector('#issue-comment-text') as HTMLTextAreaElement;
      text.value = '  Voortgang: **half klaar**. ';
      text.dispatchEvent(new Event('input'));
      await stable();
      (document.querySelector('form button[type=submit]') as HTMLButtonElement).click();

      await vi.waitFor(() => expect(backend.commentOnIssue).toHaveBeenCalledWith(REPOSITORY.root, 7, 'Voortgang: **half klaar**.'));
      await vi.waitFor(() => expect(texts(root, '.note--ok')[0]).toContain('Commented on issue #7.'));
      expect(backend.closeIssue).not.toHaveBeenCalled();
    });

    it('vraagt eerst een token voor een reactie, in plaats van om tekst', async () => {
      backend.repositoryActivity.mockResolvedValue(activity({ hasToken: false }));
      const root = await render();

      button(aside(root), 'Comment').click();

      await vi.waitFor(() => expect(texts(root, '.note')[0]).toContain('needs a token for forge.example'));
      expect(document.querySelector('#issue-comment-text')).toBeNull();
      expect(backend.commentOnIssue).not.toHaveBeenCalled();
    });

    it('biedt ook bij een gesloten issue een reactie', async () => {
      backend.issueDetails.mockResolvedValue({ ...DETAILS, state: 'closed' });
      const root = await render();

      await vi.waitFor(() => expect(texts(aside(root), '.head__summary')[0]).toContain('Closed'));
      expect(button(aside(root), 'Comment')).toBeDefined();
    });

    it('biedt geen Close issue voor een issue die al dicht is', async () => {
      backend.issueDetails.mockResolvedValue({ ...DETAILS, state: 'closed' });
      const root = await render();

      await vi.waitFor(() => expect(texts(aside(root), '.head__summary')[0]).toContain('Closed'));
      expect(() => button(aside(root), 'Close issue')).toThrow();
    });

    it('vraagt eerst een token voor het sluiten, in plaats van om een reactie', async () => {
      backend.repositoryActivity.mockResolvedValue(activity({ hasToken: false }));
      const root = await render();

      button(aside(root), 'Close issue').click();

      await vi.waitFor(() => expect(texts(root, '.note')[0]).toContain('needs a token for forge.example'));
      expect(document.querySelector('#issue-close-comment')).toBeNull();
      expect(backend.closeIssue).not.toHaveBeenCalled();
    });

    it('biedt nog steeds een agent als de beschrijving niet te lezen is', async () => {
      backend.issueDetails.mockRejectedValue(new AppError('forge_no_access', ''));
      const root = await render();

      await vi.waitFor(() => expect(aside(root).textContent).toContain('could not be read'));
      expect(button(aside(root), 'New agent on #7').disabled).toBe(false);
    });

    it('kopieert de link en de issue als opdracht', async () => {
      const copy = vi.spyOn(TestBed.inject(Clipboard), 'copy').mockReturnValue(true);
      const root = await render();

      await vi.waitFor(() => expect(aside(root).querySelector('app-markdown')).not.toBeNull());
      button(aside(root), 'Copy link').click();
      expect(copy).toHaveBeenLastCalledWith('https://forge/issues/7');
      button(aside(root), 'Copy as task').click();
      expect(copy.mock.lastCall?.[0]).toContain('Work on issue #7: Crash on start');
    });
  });

  it('toont een pull request met de runs van zijn branch, en vergelijkt head met base', async () => {
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    const root = await render();

    root.querySelectorAll<HTMLButtonElement>('.row')[1].click();
    await stable();

    expect(texts(aside(root), '.head__title')).toEqual(['Add tab #12']);
    expect(texts(aside(root), '.head__summary')).toEqual(['Draft · feature → main · by bob']);
    expect(aside(root).textContent).toContain('No runs on this branch');

    button(aside(root), 'Compare feature with main').click();
    expect(navigate).toHaveBeenCalledWith(['/compare'], { queryParams: { a: 'main', b: 'feature', diff: null } });
    button(aside(root), 'Open on the forge').click();
    expect(backend.openUrl).toHaveBeenCalledWith('https://forge/pulls/12');
  });

  describe('De runs van een commit', () => {

    it('tonen elke workflow met zijn log, en zeggen dat geen latere commit hem al groen maakte', async () => {
      const root = await render();

      root.querySelectorAll<HTMLButtonElement>('.row')[2].click();
      await stable();

      expect(texts(aside(root), '.head__title')).toEqual(['Build and test']);
      expect(texts(aside(root), '.workflow__name')).toEqual(['ci']);
      expect(aside(root).querySelector('.card--bad')?.textContent).toContain('No later commit on main passed this yet.');

      button(aside(root), 'Open the failed log').click();
      expect(backend.openUrl).toHaveBeenCalledWith('https://forge/run/2');
    });

    it('noemen de latere commit die hem weer groen maakte, met Compare en History', async () => {
      backend.repositoryActivity.mockResolvedValue(
        activity({
          runs: [
            { name: 'ci', title: 'Fix the build', branch: 'main', sha: PASSED, event: 'push', state: 'passed', url: 'https://forge/run/3', started: '2026-11-23T11:00:00Z' },
            { name: 'ci', title: 'Build and test', branch: 'main', sha: FAILED, event: 'push', state: 'failed', url: 'https://forge/run/2', started: '2026-11-23T10:00:00Z' },
          ],
        }),
      );
      const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
      const navigateByUrl = vi.spyOn(TestBed.inject(Router), 'navigateByUrl').mockResolvedValue(true);
      const root = await render();

      expect(texts(root, '.head__summary')[0]).toContain('main is green since');
      root.querySelectorAll<HTMLButtonElement>('.row')[3].click();
      await stable();

      expect(aside(root).querySelector('.card--ok')?.textContent?.replace(/\s+/g, ' ')).toContain('Fixed since: a later commit on main, 1234567, passed at');
      button(aside(root), 'Compare with 1234567').click();
      expect(navigate).toHaveBeenCalledWith(['/compare'], { queryParams: { a: FAILED, b: PASSED, diff: null } });
      button(aside(root), 'Show commit in History').click();
      await vi.waitFor(() => expect(navigateByUrl).toHaveBeenCalledWith('/history'));
    });
  });

  describe('New pull request', () => {

    const BASE = {
      commit: 'a'.repeat(40), remote: false, current: false, upstream: '', upstreamGone: false, ahead: 0, behind: 0, commitTime: new Date('2026-11-24T10:00:00Z'),
      baseAhead: 1, baseBehind: 0, sameChange: false,
    };

    beforeEach(() => {
      backend.branches.mockResolvedValue({
        branches: [
          { ...BASE, name: 'main', subject: 'Release 1.0' },
          { ...BASE, name: 'feature/tab', current: true, subject: 'Add the tab' },
          { ...BASE, name: 'fix/crash', subject: 'Fix the crash on start' },
          { ...BASE, name: 'origin/main', remote: true, subject: 'Release 1.0' },
        ],
        tags: [],
        remotes: ['origin'],
      });
      backend.createPullRequest.mockResolvedValue({ url: 'https://forge/pulls/13', number: 13, name: 'pull request', existing: false, warnings: [] });
    });

    function field<T extends HTMLElement>(id: string): T {

      return document.querySelector(`#${id}`) as T;
    }

    it('begint met de branch van de tab en main als base, en pusht en maakt hem', async () => {
      const root = await render();

      button(root.querySelector('.head') as HTMLElement, 'New pull request').click();
      await vi.waitFor(async () => {
        await stable();
        expect(document.querySelector('#pr-branch')).not.toBeNull();
      });

      expect(Array.from(field<HTMLSelectElement>('pr-branch').options).map((option) => option.value)).toEqual(['', 'feature/tab', 'fix/crash']);
      expect(field<HTMLSelectElement>('pr-branch').value).toBe('feature/tab');
      expect(field<HTMLInputElement>('pr-title').value).toBe('Add the tab');
      expect(field<HTMLInputElement>('pr-base').value).toBe('main');

      (document.querySelector('form button[type=submit]') as HTMLButtonElement).click();

      await vi.waitFor(() => expect(backend.createPullRequest).toHaveBeenCalledWith(REPOSITORY.root, {
        branch: 'feature/tab', base: 'main', title: 'Add the tab', body: '', draft: false, labels: [], reviewers: [],
      }));
      await vi.waitFor(() => expect(texts(root, '.note--ok')[0]).toContain('Created pull request #13 for feature/tab.'));
      expect(backend.repositoryActivity).toHaveBeenCalledTimes(2);
    });

    it('vraagt eerst een token, zonder de dialoog te openen', async () => {
      backend.repositoryActivity.mockResolvedValue(activity({ hasToken: false }));
      const root = await render();

      expect(texts(root, '.head .chip')).toEqual(['Read-only · Add token…']);
      button(root.querySelector('.head') as HTMLElement, 'New pull request').click();
      await vi.waitFor(() => expect(texts(root, '.note')[0]).toContain('needs a token'));

      await stable();
      expect(document.querySelector('#pr-branch')).toBeNull();
      expect(backend.createPullRequest).not.toHaveBeenCalled();
    });
  });

  describe('New issue', () => {

    function fillIn(title: string): void {

      const titleInput = document.querySelector('#issue-title') as HTMLInputElement;

      titleInput.value = title;
      titleInput.dispatchEvent(new Event('input'));
    }

    it('maakt de issue, ververst de lijst en linkt ernaar', async () => {
      const root = await render();

      button(root.querySelector('.head') as HTMLElement, 'New issue').click();
      await vi.waitFor(() => expect(document.querySelector('#issue-title')).not.toBeNull());

      const submit = document.querySelector('form button[type=submit]') as HTMLButtonElement;
      fillIn('  Add dark mode ');
      TestBed.tick();
      (document.querySelector('#issue-body') as HTMLTextAreaElement).value = 'Please';
      (document.querySelector('#issue-body') as HTMLTextAreaElement).dispatchEvent(new Event('input'));
      await vi.waitFor(() => expect(submit.disabled).toBe(false));
      submit.click();

      await vi.waitFor(() => expect(backend.createIssue).toHaveBeenCalledWith(REPOSITORY.root, { title: 'Add dark mode', body: 'Please' }));
      await vi.waitFor(() => expect(texts(root, '.note--ok')[0]).toContain('Created issue #8 and assigned it to you.'));
      button(root.querySelector('.note--ok') as HTMLElement, 'Open it on the forge').click();
      expect(backend.openUrl).toHaveBeenCalledWith('https://forge.example/issues/8');
      expect(backend.repositoryActivity).toHaveBeenCalledTimes(2);
    });

    it('zegt het als de forge de issue niet aan de gebruiker toewees', async () => {
      backend.createIssue.mockResolvedValue({ url: 'https://forge.example/issues/8', number: 8 });
      const root = await render();

      button(root.querySelector('.head') as HTMLElement, 'New issue').click();
      await vi.waitFor(() => expect(document.querySelector('#issue-title')).not.toBeNull());
      fillIn('Broken');
      await vi.waitFor(() => expect((document.querySelector('form button[type=submit]') as HTMLButtonElement).disabled).toBe(false));
      (document.querySelector('form button[type=submit]') as HTMLButtonElement).click();

      await vi.waitFor(() => expect(texts(root, '.note--ok')[0]).toContain('Created issue #8. The forge did not assign it to you.'));
    });

    it('toont wat de forge zei als het mislukt', async () => {
      backend.createIssue.mockRejectedValue(new AppError('forge_no_token', ''));
      const root = await render();

      button(root.querySelector('.head') as HTMLElement, 'New issue').click();
      await vi.waitFor(() => expect(document.querySelector('#issue-title')).not.toBeNull());
      fillIn('Broken');
      await vi.waitFor(() => expect((document.querySelector('form button[type=submit]') as HTMLButtonElement).disabled).toBe(false));
      (document.querySelector('form button[type=submit]') as HTMLButtonElement).click();

      await vi.waitFor(() => expect(lastErrorText()).toContain('no login for this forge'));
    });

    it('zegt dat er een token nodig is, linkt naar Forge tokens, en houdt op zodra er een is', async () => {
      backend.repositoryActivity.mockResolvedValue(activity({ host: 'forgejo.example.org', hasToken: false }));
      const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
      const root = await render();

      expect(root.textContent).not.toContain('needs a token');
      button(root.querySelector('.head') as HTMLElement, 'New issue').click();
      await stable();

      expect(document.querySelector('#issue-title')).toBeNull();
      expect(texts(root, '.note')[0]).toContain('needs a token for forgejo.example.org');

      button(root.querySelector('.note') as HTMLElement, 'Add a token').click();
      expect(navigate).toHaveBeenCalledWith(['/settings'], { queryParams: { section: 'forges' } });

      backend.repositoryActivity.mockResolvedValue(activity({ host: 'forgejo.example.org', hasToken: true }));
      backend.emitForgeChanged(REPOSITORY.root);
      await vi.waitFor(() => expect(backend.repositoryActivity).toHaveBeenCalledTimes(2));
      await vi.waitFor(() => expect(root.textContent).not.toContain('needs a token'));
      expect(backend.createIssue).not.toHaveBeenCalled();
    });
  });

  it('zegt dat er geen remote is, met Add remote… en Create repository and push…', async () => {
    backend.repositoryActivity.mockResolvedValue(activity({ supported: false, runs: [], issues: [], requests: [], reason: 'no-forge' }));
    await open();

    const fixture = TestBed.createComponent(RepositoryPage);
    const root = fixture.nativeElement as HTMLElement;

    fixture.autoDetectChanges();
    await vi.waitFor(() => expect(texts(root, '.empty__title')).toEqual(['This repository has no remote']));

    expect(texts(root, '.head__summary')).toEqual(['No remote yet']);
    expect(button(root, 'Add remote…')).toBeTruthy();
    expect(button(root, 'Create repository and push…')).toBeTruthy();
  });

  it('zegt waarom hij leeg is zonder forge achter de remote, met Remotes…', async () => {
    backend.remotes.mockResolvedValue([{ name: 'origin', url: 'https://example.invalid/me/demo.git', pushUrl: '', default: false }]);
    backend.repositoryActivity.mockResolvedValue(activity({ supported: false, runs: [], issues: [], requests: [], reason: 'no-forge' }));
    await open();

    const fixture = TestBed.createComponent(RepositoryPage);
    const root = fixture.nativeElement as HTMLElement;

    fixture.autoDetectChanges();
    await vi.waitFor(() => expect(root.querySelector('.empty__title')).not.toBeNull());

    expect(texts(root, '.head__summary')).toEqual(['No forge behind the remote']);
    expect(() => button(root.querySelector('.head') as HTMLElement, 'New issue')).toThrow();
    expect(button(root, 'Remotes…')).toBeTruthy();
  });

  it('zegt het als de forge niet antwoordde, met Try again, en houdt de lijsten', async () => {
    backend.repositoryActivity.mockResolvedValue(activity({ reason: 'unreachable' }));
    const root = await render();

    expect(texts(root, '.note--warning')[0]).toContain('forge.example did not answer.');
    expect(root.querySelectorAll('.row').length).toBe(4);
    button(root.querySelector('.note--warning') as HTMLElement, 'Try again').click();
    await vi.waitFor(() => expect(backend.repositoryActivity).toHaveBeenCalledTimes(2));
  });

  it('laat de backend pollen zolang de tab open is, ververst op zijn melding, en stopt als de tab dichtgaat', async () => {
    await open();

    const fixture = TestBed.createComponent(RepositoryPage);
    const root = fixture.nativeElement as HTMLElement;

    fixture.autoDetectChanges();
    await vi.waitFor(() => expect(root.querySelector('.row')).not.toBeNull());
    expect(backend.watchActivity).toHaveBeenCalledWith(REPOSITORY.root);
    expect(backend.repositoryActivity).toHaveBeenCalledTimes(1);

    backend.repositoryActivity.mockResolvedValue(activity({ issues: [] }));
    backend.emitForgeChanged(REPOSITORY.root);
    await vi.waitFor(() => expect(backend.repositoryActivity).toHaveBeenCalledTimes(2));
    await vi.waitFor(() => expect(root.textContent).not.toContain('Crash on start'));

    fixture.destroy();
    expect(backend.unwatchActivity).toHaveBeenCalledWith(REPOSITORY.root);
  });

  it('opent bij de lijst en het ding uit een link van Across repositories', async () => {
    TestBed.overrideProvider(ActivatedRoute, {
      useValue: { snapshot: { queryParamMap: convertToParamMap({ view: 'requests', choose: 'request:12' }) }, queryParamMap: of(convertToParamMap({ view: 'requests' })) },
    });

    const root = await render();

    expect(root.querySelector('.list [role="radio"][aria-checked="true"]')?.textContent).toContain('Pull requests');
    await vi.waitFor(() => expect(aside(root).textContent).toContain('Add tab'));
    expect(root.querySelector('.row--chosen')?.textContent).toContain('Add tab');
    expect(texts(root, '#issues-heading')).toEqual([]);
  });

  it('wisselt naar Remotes: de remotes als kaarten, met Fetch all en Add remote… in de kop, en onthoudt dat', async () => {
    backend.remotes.mockResolvedValue([{ name: 'origin', url: 'https://codeberg.org/me/demo.git', pushUrl: '', default: false }]);
    const root = await render();

    expect(button(root.querySelector('.head') as HTMLElement, 'Remotes').textContent).toContain('1');
    button(root.querySelector('.head') as HTMLElement, 'Remotes').click();
    await vi.waitFor(() => expect(root.querySelector('app-remotes-view .card')).not.toBeNull());

    expect(texts(root, '.head__summary')).toEqual(['1 remote: origin on Codeberg.']);
    expect(button(root.querySelector('.head') as HTMLElement, 'Add remote…')).toBeTruthy();
    expect(() => button(root.querySelector('.head') as HTMLElement, 'New pull request')).toThrow();
    expect(root.querySelector('.row')).toBeNull();
    expect(localStorage.getItem('repository-page')).toBe('remotes');

    button(root.querySelector('.head') as HTMLElement, 'Activity').click();
    await vi.waitFor(() => expect(root.querySelector('.row')).not.toBeNull());
  });

  it('opent Remotes met ?view=remotes, zoals het palet vraagt', async () => {
    TestBed.overrideProvider(ActivatedRoute, { useValue: { snapshot: { queryParamMap: convertToParamMap({ view: 'remotes' }) }, queryParamMap: of(convertToParamMap({ view: 'remotes' })) } });
    await open();

    const fixture = TestBed.createComponent(RepositoryPage);
    const root = fixture.nativeElement as HTMLElement;

    fixture.autoDetectChanges();
    await vi.waitFor(() => expect(root.querySelector('app-remotes-view')).not.toBeNull());
  });
});
