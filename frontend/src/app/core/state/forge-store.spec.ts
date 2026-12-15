import { TestBed } from '@angular/core/testing';

import { AppError } from '../wails/app-error';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { lastErrorToast, messageOf } from '../../testing/toasts';
import { ForgeStore } from './forge-store';
import { RepositoryStore } from './repository-store';

const SUPPORT = { supported: true, name: 'merge request', host: 'gitlab.com', hasToken: true };

describe('ForgeStore', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  async function open(): Promise<ForgeStore> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    return TestBed.inject(ForgeStore);
  }

  it('weet of de forge een request kan maken, en hoe hij het noemt', async () => {
    backend.pullRequestSupport.mockResolvedValue(SUPPORT);

    const store = await open();

    await vi.waitFor(() => expect(store.canRequest()).toBe(true));
    expect(store.name()).toBe('merge request');
    expect(backend.pullRequestSupport).toHaveBeenCalledWith(REPOSITORY.root);
  });

  it('biedt niets aan zonder forge die de app kent', async () => {
    const store = await open();

    await vi.waitFor(() => expect(backend.pullRequestSupport).toHaveBeenCalled());

    expect(store.canRequest()).toBe(false);
    expect(store.name()).toBe('pull request');
  });

  it('maakt de request, en meldt de fout als dat niet lukt', async () => {
    backend.pullRequestSupport.mockResolvedValue(SUPPORT);

    const store = await open();
    const input = { branch: 'agent/one', base: 'main', title: 'Add retries', body: '', draft: false, labels: [], reviewers: [] };

    expect(await store.createRequest(input)).toEqual({ url: 'https://forge.example/pulls/1', number: 1, name: 'pull request', existing: false, warnings: [] });
    expect(backend.createPullRequest).toHaveBeenCalledWith(REPOSITORY.root, input);

    backend.createPullRequest.mockRejectedValue(new AppError('forge_request_exists', ''));

    expect(await store.createRequest(input)).toBeNull();
    expect(lastErrorToast()?.message).toBe(messageOf('forge_request_exists'));
  });

  it('maakt een issue, en meldt de fout als dat niet lukt', async () => {
    const store = await open();
    const input = { title: 'Add dark mode', body: '' };

    expect(await store.createIssue(input)).toEqual({ url: 'https://forge.example/issues/8', number: 8, assignee: 'me' });
    expect(backend.createIssue).toHaveBeenCalledWith(REPOSITORY.root, input);

    backend.createIssue.mockRejectedValue(new AppError('forge_no_token', ''));

    expect(await store.createIssue(input)).toBeNull();
    expect(lastErrorToast()?.message).toBe(messageOf('forge_no_token'));
  });
});
