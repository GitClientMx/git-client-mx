import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';

import { AppError } from '../../core/wails/app-error';
import { RepositoryStore } from '../../core/state/repository-store';
import { RepositoryActivity } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { RepositoryPage } from './repository-page';

function activity(extra: Partial<RepositoryActivity> = {}): RepositoryActivity {

  return {
    supported: true,
    name: 'pull request',
    runs: [
      { name: 'ci', title: 'Build and test', branch: 'main', sha: 'abcdef1234567', event: 'push', state: 'failed', url: 'https://forge/run/2', started: '2026-11-23T10:00:00Z' },
      { name: 'ci', title: 'Build and test', branch: 'main', sha: '1234567abcdef', event: 'push', state: 'passed', url: 'https://forge/run/1', started: '2026-11-23T09:00:00Z' },
    ],
    issues: [{ number: 7, url: 'https://forge/issues/7', title: 'Crash on start', author: 'ada', comments: 2, updated: '' }],
    requests: [{ number: 12, url: 'https://forge/pulls/12', title: 'Add tab', author: 'bob', draft: true, head: 'feature', base: 'main', updated: '' }],
    reason: '',
    running: false,
    host: 'forge.example',
    hasToken: true,
    ...extra,
  };
}

describe('RepositoryPage', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    backend.repositoryActivity.mockResolvedValue(activity());
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
  });

  async function open(): Promise<void> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    TestBed.tick();
  }

  async function render(): Promise<HTMLElement> {

    await open();

    const fixture = TestBed.createComponent(RepositoryPage);
    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.querySelector('.row')).not.toBeNull());
    await fixture.whenStable();

    return root;
  }

  it('lists the runs, pull requests and issues', async () => {
    const root = await render();

    const rows = Array.from(root.querySelectorAll('.row')).map((row) => row.textContent?.replace(/\s+/g, ' ').trim());
    expect(rows).toHaveLength(4);
    expect(rows[0]).toContain('Failed');
    expect(rows[0]).toContain('abcdef1');
    expect(rows[1]).toContain('Passed');
    expect(rows[2]).toContain('#12');
    expect(rows[2]).toContain('draft');
    expect(rows[3]).toContain('#7');
  });

  it('marks a failed run with a word and a border, not with colour alone', async () => {
    const root = await render();

    const failed = root.querySelector('.row--failed');
    expect(failed?.textContent).toContain('Failed');
  });

  it('opens a row on the forge', async () => {
    const root = await render();

    (root.querySelectorAll('.row__main')[2] as HTMLButtonElement).click();

    expect(backend.openUrl).toHaveBeenCalledWith('https://forge/pulls/12');
  });

  it('says why it is empty when there is no forge', async () => {
    backend.repositoryActivity.mockResolvedValue(activity({ supported: false, runs: [], issues: [], requests: [], reason: 'no-forge' }));

    await open();

    const fixture = TestBed.createComponent(RepositoryPage);
    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.querySelector('.empty__title')).not.toBeNull());

    expect(root.querySelector('.notice')?.textContent).toContain('no remote on a forge');
  });

  it('says why when the forge did not answer, and keeps the lists', async () => {
    backend.repositoryActivity.mockResolvedValue(activity({ reason: 'unreachable' }));
    await open();

    const fixture = TestBed.createComponent(RepositoryPage);
    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.querySelector('.notice')).not.toBeNull());

    expect(root.querySelector('.notice')?.textContent).toContain('did not answer in time');
    expect(root.querySelectorAll('.row').length).toBe(4);
  });

  describe('New issue', () => {

    function fillIn(title: string): void {

      const titleInput = document.querySelector('#issue-title') as HTMLInputElement;

      titleInput.value = title;
      titleInput.dispatchEvent(new Event('input'));
    }

    function newIssueButton(root: HTMLElement): HTMLButtonElement {

      return Array.from(root.querySelectorAll('.toolbar button')).find((button) => button.textContent?.includes('New issue')) as HTMLButtonElement;
    }

    it('creates the issue, refreshes the list and links to it', async () => {
      const root = await render();

      newIssueButton(root).click();
      await vi.waitFor(() => expect(document.querySelector('#issue-title')).not.toBeNull());

      const submit = document.querySelector('form button[type=submit]') as HTMLButtonElement;
      fillIn('  Add dark mode ');
      TestBed.tick();
      (document.querySelector('#issue-body') as HTMLTextAreaElement).value = 'Please';
      (document.querySelector('#issue-body') as HTMLTextAreaElement).dispatchEvent(new Event('input'));
      await vi.waitFor(() => expect(submit.disabled).toBe(false));
      submit.click();

      await vi.waitFor(() => expect(backend.createIssue).toHaveBeenCalledWith(REPOSITORY.root, { title: 'Add dark mode', body: 'Please' }));
      await vi.waitFor(() => expect(root.querySelector('.notice')?.textContent).toContain('Created issue #8'));
      expect(backend.repositoryActivity).toHaveBeenCalledTimes(2);
    });

    it('does not create an issue when the dialog is canceled', async () => {
      const root = await render();

      newIssueButton(root).click();
      await vi.waitFor(() => expect(document.querySelector('#issue-title')).not.toBeNull());

      const cancel = Array.from(document.querySelectorAll('form button')).find((button) => button.textContent?.trim() === 'Cancel') as HTMLButtonElement;
      cancel.click();
      await vi.waitFor(() => expect(document.querySelector('#issue-title')).toBeNull());

      expect(backend.createIssue).not.toHaveBeenCalled();
    });

    it('shows what the forge said when it fails', async () => {
      backend.createIssue.mockRejectedValue(new AppError('forge_no_token', ''));
      const root = await render();

      newIssueButton(root).click();
      await vi.waitFor(() => expect(document.querySelector('#issue-title')).not.toBeNull());
      fillIn('Broken');
      await vi.waitFor(() => expect((document.querySelector('form button[type=submit]') as HTMLButtonElement).disabled).toBe(false));
      (document.querySelector('form button[type=submit]') as HTMLButtonElement).click();

      await vi.waitFor(() => expect(root.querySelector('app-error-banner')?.textContent).toContain('no login for this forge'));
    });

    it('says a token is needed before asking for an issue, links to Forge tokens, and stops saying it once there is one', async () => {
      backend.repositoryActivity.mockResolvedValue(activity({ host: 'forgejo.example.org', hasToken: false }));
      const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
      await open();

      const fixture = TestBed.createComponent(RepositoryPage);
      const root = fixture.nativeElement as HTMLElement;

      await vi.waitFor(() => expect(root.querySelector('.row')).not.toBeNull());
      await fixture.whenStable();
      expect(root.textContent).not.toContain('needs a token');

      newIssueButton(root).click();
      await fixture.whenStable();

      expect(document.querySelector('#issue-title')).toBeNull();
      expect(root.querySelector('.notice')?.textContent).toContain('needs a token for forgejo.example.org');

      (Array.from(root.querySelectorAll('.notice button')).find((button) => button.textContent?.includes('Add a token')) as HTMLButtonElement).click();
      expect(navigate).toHaveBeenCalledWith(['/settings'], { queryParams: { section: 'forges' } });

      backend.repositoryActivity.mockResolvedValue(activity({ host: 'forgejo.example.org', hasToken: true }));
      backend.emitForgeChanged(REPOSITORY.root);
      await vi.waitFor(() => expect(backend.repositoryActivity).toHaveBeenCalledTimes(2));
      await fixture.whenStable();

      expect(root.textContent).not.toContain('needs a token');
      expect(backend.createIssue).not.toHaveBeenCalled();
    });

    it('cannot start without a forge', async () => {
      backend.repositoryActivity.mockResolvedValue(activity({ supported: false, runs: [], issues: [], requests: [], reason: 'no-forge' }));
      await open();

      const fixture = TestBed.createComponent(RepositoryPage);
      const root = fixture.nativeElement as HTMLElement;

      await vi.waitFor(() => expect(root.querySelector('.empty__title')).not.toBeNull());

      expect(newIssueButton(root).disabled).toBe(true);
    });
  });

  it('has the backend poll while the tab is open, refreshes on its message, and stops when the tab closes', async () => {
    await open();

    const fixture = TestBed.createComponent(RepositoryPage);
    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.querySelector('.row')).not.toBeNull());
    expect(backend.watchActivity).toHaveBeenCalledWith(REPOSITORY.root);
    expect(backend.repositoryActivity).toHaveBeenCalledTimes(1);

    backend.repositoryActivity.mockResolvedValue(activity({ issues: [] }));
    backend.emitForgeChanged(REPOSITORY.root);
    await vi.waitFor(() => expect(backend.repositoryActivity).toHaveBeenCalledTimes(2));
    await fixture.whenStable();
    expect(root.textContent).not.toContain('Crash on start');

    fixture.destroy();
    expect(backend.unwatchActivity).toHaveBeenCalledWith(REPOSITORY.root);
  });
});
