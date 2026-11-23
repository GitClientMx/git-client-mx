import { TestBed } from '@angular/core/testing';

import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { RepositoryActivity, RunInfo } from '../wails/backend';
import {
  ACTIVITY_FAST_POLL,
  ACTIVITY_WAIT_POLL,
  FOLLOW_RESULT_DURATION,
  FOLLOW_WAIT_LIMIT,
  RepositoryActivityStore,
  sameCommit,
} from './repository-activity-store';
import { RepositoryStore } from './repository-store';

const SHA = 'abcdef1234567890';
const KEY = 'git-client-mx.followed-push';

function run(state: string, sha = SHA): RunInfo {

  return { name: 'ci', title: 'Build', branch: 'main', sha, event: 'push', state, url: 'https://forge/run', started: '' };
}

function activity(runs: RunInfo[]): RepositoryActivity {

  return { supported: true, name: 'pull request', runs, issues: [], requests: [], reason: '', running: runs.some((item) => item.state === 'running') };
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

  it('follows the run of a push from waiting, through running, to passed, and then stops asking', async () => {
    const store = await open();

    store.follow(REPOSITORY.root, SHA);
    await vi.advanceTimersByTimeAsync(0);
    expect(store.followState()).toBe('waiting');

    backend.repositoryActivity.mockResolvedValue(activity([run('running')]));
    await vi.advanceTimersByTimeAsync(ACTIVITY_WAIT_POLL);
    expect(store.followState()).toBe('running');

    backend.repositoryActivity.mockResolvedValue(activity([run('passed')]));
    await vi.advanceTimersByTimeAsync(ACTIVITY_FAST_POLL);
    expect(store.followState()).toBe('passed');
    expect(localStorage.getItem(KEY)).toBeNull();

    const calls = backend.repositoryActivity.mock.calls.length;
    await vi.advanceTimersByTimeAsync(ACTIVITY_FAST_POLL * 3);
    expect(backend.repositoryActivity.mock.calls.length).toBe(calls);

    await vi.advanceTimersByTimeAsync(FOLLOW_RESULT_DURATION);
    expect(store.followState()).toBeNull();
  });

  it('ignores runs of other commits', async () => {
    const store = await open();

    backend.repositoryActivity.mockResolvedValue(activity([run('passed', 'ffffffffffff')]));
    store.follow(REPOSITORY.root, SHA);
    await vi.advanceTimersByTimeAsync(0);

    expect(store.followState()).toBe('waiting');
  });

  it('gives up when no run appears, as for a repository without CI', async () => {
    const store = await open();

    store.follow(REPOSITORY.root, SHA);
    await vi.advanceTimersByTimeAsync(FOLLOW_WAIT_LIMIT + ACTIVITY_WAIT_POLL);

    expect(store.followState()).toBeNull();
    expect(localStorage.getItem(KEY)).toBeNull();
  });

  it('remembers the push, so the app can restart and carry on', async () => {
    const store = await open();

    store.follow(REPOSITORY.root, SHA);
    await vi.advanceTimersByTimeAsync(0);

    expect(JSON.parse(localStorage.getItem(KEY) ?? '{}')).toMatchObject({ root: REPOSITORY.root, sha: SHA });
  });

  it('picks up a stored push when the repository opens', async () => {
    localStorage.setItem(KEY, JSON.stringify({ root: REPOSITORY.root, sha: SHA, at: Date.now() }));
    backend.repositoryActivity.mockResolvedValue(activity([run('running')]));

    const store = await open();
    await vi.advanceTimersByTimeAsync(0);

    expect(store.followState()).toBe('running');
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
