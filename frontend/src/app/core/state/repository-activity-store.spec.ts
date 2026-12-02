import { TestBed } from '@angular/core/testing';

import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { RepositoryActivity, RunInfo } from '../wails/backend';
import { FOLLOW_RESULT_DURATION, FOLLOW_WAIT_LIMIT, RepositoryActivityStore, sameCommit } from './repository-activity-store';
import { RepositoryStore } from './repository-store';

const SHA = 'abcdef1234567890';
const KEY = 'git-client-mx.followed-push';

function run(state: string, sha = SHA): RunInfo {

  return { name: 'ci', title: 'Build', branch: 'main', sha, event: 'push', state, url: 'https://forge/run', started: '' };
}

function activity(runs: RunInfo[]): RepositoryActivity {

  return {
    supported: true, name: 'pull request', runs, issues: [], requests: [], reason: '', running: runs.some((item) => item.state === 'running'), host: 'forge', hasToken: true, noIssues: false,
  };
}

describe('RepositoryActivityStore', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    localStorage.removeItem(KEY);
    vi.useFakeTimers();
    backend = createFakeBackend();
    backend.repositoryActivity.mockResolvedValue(activity([]));
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  afterEach(() => {
    vi.useRealTimers();
    localStorage.removeItem(KEY);
  });

  async function open(): Promise<RepositoryActivityStore> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    TestBed.tick();

    return TestBed.inject(RepositoryActivityStore);
  }

  it('has the backend poller ask the forge itself when the user clicks Refresh', async () => {
    const store = await open();

    backend.boostActivity.mockClear();
    backend.repositoryActivity.mockClear();

    await store.refreshNow();

    expect(backend.boostActivity).toHaveBeenCalledWith(REPOSITORY.root);
    expect(backend.repositoryActivity).toHaveBeenCalledWith(REPOSITORY.root);
  });

  it('follows the run of a push from waiting, through running, to passed, and then stops the backend poller', async () => {
    const store = await open();

    store.follow(REPOSITORY.root, SHA);
    await vi.advanceTimersByTimeAsync(0);
    expect(store.followState()).toBe('waiting');
    expect(backend.watchActivity).toHaveBeenCalledWith(REPOSITORY.root);
    expect(backend.boostActivity).toHaveBeenCalledWith(REPOSITORY.root);

    // De backend meldt een verandering; de store vraagt dan het nieuwe antwoord.
    backend.repositoryActivity.mockResolvedValue(activity([run('running')]));
    backend.emitForgeChanged(REPOSITORY.root);
    await vi.advanceTimersByTimeAsync(0);
    expect(store.followState()).toBe('running');

    backend.repositoryActivity.mockResolvedValue(activity([run('passed')]));
    backend.emitForgeChanged(REPOSITORY.root);
    await vi.advanceTimersByTimeAsync(0);
    expect(store.followState()).toBe('passed');
    expect(localStorage.getItem(KEY)).toBeNull();
    expect(backend.unwatchActivity).toHaveBeenCalledWith(REPOSITORY.root);

    await vi.advanceTimersByTimeAsync(FOLLOW_RESULT_DURATION);
    expect(store.followState()).toBeNull();
  });

  it('does not ask the backend by itself: only a message makes it ask again', async () => {
    const store = await open();

    store.follow(REPOSITORY.root, SHA);
    await vi.advanceTimersByTimeAsync(0);
    const calls = backend.repositoryActivity.mock.calls.length;

    await vi.advanceTimersByTimeAsync(60_000);
    expect(backend.repositoryActivity.mock.calls.length).toBe(calls);
  });

  it('ignores messages about another repository', async () => {
    const store = await open();

    store.watch();
    await vi.advanceTimersByTimeAsync(0);
    const calls = backend.repositoryActivity.mock.calls.length;

    backend.emitForgeChanged('D:\\other');
    await vi.advanceTimersByTimeAsync(0);

    expect(backend.repositoryActivity.mock.calls.length).toBe(calls);
  });

  it('asks once more when a message comes while it is still asking', async () => {
    const store = await open();
    let release: (value: RepositoryActivity) => void = () => undefined;

    store.watch();
    await vi.advanceTimersByTimeAsync(0);

    backend.repositoryActivity.mockReturnValueOnce(new Promise<RepositoryActivity>((resolve) => (release = resolve)));
    void store.refresh();
    backend.emitForgeChanged(REPOSITORY.root);
    const calls = backend.repositoryActivity.mock.calls.length;

    release(activity([run('running')]));
    await vi.advanceTimersByTimeAsync(0);

    expect(backend.repositoryActivity.mock.calls.length).toBe(calls + 1);
  });

  it('ignores runs of other commits', async () => {
    const store = await open();

    backend.repositoryActivity.mockResolvedValue(activity([run('passed', 'ffffffffffff')]));
    store.follow(REPOSITORY.root, SHA);
    await vi.advanceTimersByTimeAsync(0);

    expect(store.followState()).toBe('waiting');
  });

  it('gives up when no run appears, as for a repository without CI, even when the forge says nothing', async () => {
    const store = await open();

    store.follow(REPOSITORY.root, SHA);
    await vi.advanceTimersByTimeAsync(FOLLOW_WAIT_LIMIT + 1000);

    expect(store.followState()).toBeNull();
    expect(localStorage.getItem(KEY)).toBeNull();
    expect(backend.unwatchActivity).toHaveBeenCalledWith(REPOSITORY.root);
  });

  it('keeps the backend poller while the tab is open, and stops it when the tab closes', async () => {
    const store = await open();

    store.watch();
    store.watch();
    await vi.advanceTimersByTimeAsync(0);
    expect(backend.watchActivity).toHaveBeenCalledTimes(1);

    store.unwatch();
    expect(backend.unwatchActivity).not.toHaveBeenCalled();

    store.unwatch();
    expect(backend.unwatchActivity).toHaveBeenCalledWith(REPOSITORY.root);
  });

  it('remembers the push, so the app can restart and carry on', async () => {
    const store = await open();

    store.follow(REPOSITORY.root, SHA);
    await vi.advanceTimersByTimeAsync(0);

    expect(JSON.parse(localStorage.getItem(KEY) ?? '{}')).toMatchObject({ root: REPOSITORY.root, sha: SHA });
  });

  it('picks up a stored push when the repository opens, and asks the backend to poll', async () => {
    localStorage.setItem(KEY, JSON.stringify({ root: REPOSITORY.root, sha: SHA, at: Date.now() }));
    backend.repositoryActivity.mockResolvedValue(activity([run('running')]));

    const store = await open();
    await vi.advanceTimersByTimeAsync(0);

    expect(store.followState()).toBe('running');
    expect(backend.watchActivity).toHaveBeenCalledWith(REPOSITORY.root);
  });

  it('drops a stored push that is too old', async () => {
    localStorage.setItem(KEY, JSON.stringify({ root: REPOSITORY.root, sha: SHA, at: Date.now() - 60 * 60_000 }));

    const store = await open();
    await vi.advanceTimersByTimeAsync(0);

    expect(store.followState()).toBeNull();
  });

  it('only follows a push in the open repository', async () => {
    const store = await open();

    store.follow('D:\\other', SHA);

    expect(store.followState()).toBeNull();
  });

  it('matches abbreviated commits', () => {
    expect(sameCommit('abcdef1', SHA)).toBe(true);
    expect(sameCommit('', SHA)).toBe(false);
    expect(sameCommit('1234567', SHA)).toBe(false);
  });
});
