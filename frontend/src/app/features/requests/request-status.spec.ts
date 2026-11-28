import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { RequestInfo } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { RequestStatus } from './request-status';
import { allowHeavySpec } from '../../testing/heavy-spec';

@Component({ selector: 'app-host', imports: [RequestStatus], template: '<app-request-status [branch]="branch" />' })
class Host {
  branch = 'agent/retry';
}

const FOUND: RequestInfo = {
  supported: true,
  found: true,
  name: 'pull request',
  number: 7,
  url: 'https://forge.example/o/r/pulls/7',
  title: 'Add retries',
  state: 'open',
  draft: false,
  author: 'ann',
  head: 'agent/retry',
  base: 'main',
  reviewers: [
    { name: 'bob', verdict: 'approved' },
    { name: 'carol', verdict: 'pending' },
  ],
  headSha: 'abc123',
  where: 'forge.example/o/r',
  comments: 3,
  mergeable: 'ready',
  ci: 'passed',
};

// Zwaar: de eerste test laadt lazy chunks en rendert veel in jsdom; zie testing/heavy-spec.ts.
allowHeavySpec();

describe('RequestStatus', () => {
  let backend: FakeBackend;

  beforeEach(async () => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
  });

  async function render(): Promise<HTMLElement> {

    const fixture = TestBed.createComponent(Host);

    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  it('toont titel, status, feiten en reviewers van de request bij de branch', async () => {
    backend.pullRequestStatus.mockResolvedValue(FOUND);
    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('.request__title')).not.toBeNull());

    expect(backend.pullRequestStatus).toHaveBeenCalledWith(REPOSITORY.root, 'agent/retry');
    expect(root.querySelector('.request__title')?.textContent).toBe('Add retries');
    expect(root.querySelector('.request__state')?.textContent).toBe('open');
    expect(root.querySelector('.request__line')?.textContent).toBe('by ann · agent/retry → main · 3 comments · Checks passed · Ready to merge');
    expect(Array.from(root.querySelectorAll('.request__reviewer')).map((e) => e.textContent)).toEqual(['bob approved', 'carol asked']);
  });

  it('opent de request op de forge', async () => {
    backend.pullRequestStatus.mockResolvedValue(FOUND);
    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('.request__actions button')).not.toBeNull());
    root.querySelector<HTMLButtonElement>('.request__actions button')?.click();

    expect(backend.openUrl).toHaveBeenCalledWith('https://forge.example/o/r/pulls/7');
  });

  it('zegt dat er nog geen request is', async () => {
    backend.pullRequestStatus.mockResolvedValue({ ...FOUND, found: false, reviewers: [] });
    const root = await render();

    await vi.waitFor(() => expect(root.textContent).toContain('No pull request for this branch yet.'));
    expect(root.querySelector('.request__title')).toBeNull();
  });

  it('toont niets bij een forge die de app niet kan lezen', async () => {
    const root = await render();

    await vi.waitFor(() => expect(backend.pullRequestStatus).toHaveBeenCalled());
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    expect(root.querySelector('.request')).toBeNull();
  });

  it('zegt in gewone woorden dat de forge geen toegang geeft', async () => {
    backend.pullRequestStatus.mockRejectedValue(new AppError('forge_no_access', ''));
    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('.request__line--error')).not.toBeNull());
    expect(root.querySelector('.request__line--error')?.textContent).toContain('Could not read the request');
  });

  it('toont de gesprekken van de reviewers pas als de gebruiker om Comments vraagt', async () => {
    backend.pullRequestStatus.mockResolvedValue(FOUND);
    backend.reviewThreads.mockResolvedValue({ supported: true, found: true, number: 7, url: FOUND.url, name: 'pull request', threads: [] });
    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('.request__title')).not.toBeNull());

    expect(root.querySelector('app-request-comments')).toBeNull();
    expect(backend.reviewThreads).not.toHaveBeenCalled();

    [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === 'Comments')?.click();

    await vi.waitFor(() => expect(backend.reviewThreads).toHaveBeenCalledWith(REPOSITORY.root, 'agent/retry'));
    await vi.waitFor(() => expect(root.querySelector('app-request-comments')).not.toBeNull());
  });
});
