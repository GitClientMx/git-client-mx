import { Clipboard } from '@angular/cdk/clipboard';
import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { ReviewThread, ReviewThreads } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { lastErrorText, lastSuccessText } from '../../testing/toasts';
import { RequestComments, threadPlace } from './request-comments';

@Component({ selector: 'app-host', imports: [RequestComments], template: '<app-request-comments [branch]="branch" [path]="path" />' })
class Host {
  branch = 'agent/retry';
  path = '/work/retry';
}

function thread(overrides: Partial<ReviewThread> = {}): ReviewThread {

  return {
    id: '1', path: 'internal/a.go', line: 12, endLine: 0, side: 'new', code: '', resolved: false, outdated: false,
    comments: [{ author: 'bob', body: 'Why not a loop?', url: 'https://forge.example/o/r/pulls/7#c1', created: new Date('2026-11-20T10:00:00Z') }],
    ...overrides,
  };
}

function found(threads: ReviewThread[]): ReviewThreads {

  return { supported: true, found: true, number: 7, url: 'https://forge.example/o/r/pulls/7', name: 'pull request', threads };
}

describe('RequestComments', () => {
  let backend: FakeBackend;

  beforeEach(async () => {
    backend = createFakeBackend();
    backend.reviewThreads.mockResolvedValue(found([
      thread(),
      thread({ id: '2', path: 'b.go', line: 3, side: 'old', outdated: true, comments: [{ author: 'carol', body: 'Dead code?', url: '', created: new Date() }] }),
      thread({ id: '3', resolved: true, comments: [{ author: 'dave', body: 'Done already', url: '', created: new Date() }] }),
      thread({ id: 'c9', path: '', line: 0, comments: [{ author: 'erin', body: '<b>Please</b> rebase', url: '', created: new Date() }] }),
    ]));
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
  });

  async function render(): Promise<HTMLElement> {

    const fixture = TestBed.createComponent(Host);

    await fixture.whenStable();

    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.querySelector('.comments__list')).not.toBeNull());

    return root;
  }

  function sendButton(root: HTMLElement): HTMLButtonElement {

    return [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim().startsWith('Send')) as HTMLButtonElement;
  }

  it('toont de gesprekken met plaats en schrijver, en verbergt wat afgehandeld is', async () => {
    const root = await render();

    expect(backend.reviewThreads).toHaveBeenCalledWith(REPOSITORY.root, 'agent/retry');

    const text = root.textContent ?? '';
    expect(text).toContain('internal/a.go, line 12');
    expect(text).toContain('b.go, line 3 (old version)');
    expect(text).toContain('the code has changed');
    expect(text).toContain('Under the request');
    expect(text).not.toContain('Done already');
    expect(text).toContain('Show 1 resolved');
  });

  it('toont de tekst van reviewers als tekst en nooit als HTML', async () => {
    const root = await render();

    expect(root.querySelector('b')).toBeNull();
    expect(root.textContent).toContain('<b>Please</b> rebase');
  });

  it('kiest de open gesprekken vooraf en stuurt ze naar de agent', async () => {
    backend.sendReviewComments.mockResolvedValue({ sent: true, terminal: 't1', prompt: 'p' });
    const root = await render();

    expect(sendButton(root).textContent).toContain('Send 3 to agent');

    // Haal het gesprek op b.go weg.
    root.querySelector<HTMLInputElement>('input[aria-label^="Send b.go"]')?.click();
    await vi.waitFor(() => expect(sendButton(root).textContent).toContain('Send 2 to agent'));
    sendButton(root).click();

    await vi.waitFor(() => expect(backend.sendReviewComments).toHaveBeenCalledWith(REPOSITORY.root, '/work/retry', ['1', 'c9']));
    await vi.waitFor(() => expect(lastSuccessText()).toContain('Sent 2 conversations to Claude Code.'));
  });

  it('zet de opdracht op het klembord als Claude Code hem niet aannam', async () => {
    backend.sendReviewComments.mockResolvedValue({ sent: false, terminal: '', prompt: 'the task' });
    const copy = vi.spyOn(TestBed.inject(Clipboard), 'copy').mockReturnValue(true);
    const root = await render();

    sendButton(root).click();

    await vi.waitFor(() => expect(copy).toHaveBeenCalledWith('the task'));
    await vi.waitFor(() => expect(lastSuccessText()).toContain('Copied the task for 3 conversations'));
  });

  it('toont wat de backend weigert, en laat Send uit zonder gekozen gesprekken', async () => {
    backend.sendReviewComments.mockRejectedValue(new AppError('not_found', 'the chosen comments are no longer on the request'));
    const root = await render();

    sendButton(root).click();

    await vi.waitFor(() => expect(lastErrorText()).toContain('the chosen comments are no longer on the request'));
  });

  it('toont een fout van de forge', async () => {
    backend.reviewThreads.mockRejectedValue(new AppError('forge_no_access', ''));
    const fixture = TestBed.createComponent(Host);
    const root = fixture.nativeElement as HTMLElement;

    await fixture.whenStable();

    await vi.waitFor(() => expect(root.textContent).toContain('Could not read the comments'));
  });
});

describe('threadPlace', () => {
  it('zegt waar een gesprek staat', () => {
    expect(threadPlace(thread())).toBe('internal/a.go, line 12');
    expect(threadPlace(thread({ side: 'old' }))).toBe('internal/a.go, line 12 (old version)');
    expect(threadPlace(thread({ line: 0 }))).toBe('internal/a.go');
    expect(threadPlace(thread({ path: '', line: 0 }))).toBe('Under the request');
  });
});
