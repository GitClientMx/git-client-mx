import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY, requestAbilities, requestInfo } from '../../testing/fake-backend';
import { lastErrorText, lastSuccessText } from '../../testing/toasts';
import { RequestStatus } from './request-status';

@Component({ selector: 'app-host', imports: [RequestStatus], template: '<app-request-status [branch]="branch" />' })
class Host {
  branch = 'agent/retry';
}

const OPEN = requestInfo({
  supported: true,
  found: true,
  number: 7,
  title: 'Add retries',
  state: 'open',
  head: 'agent/retry',
  base: 'main',
  where: 'codeberg.org/team/app',
});

describe('Comment… and Reply… in RequestStatus', () => {
  let backend: FakeBackend;

  beforeEach(async () => {
    backend = createFakeBackend();
    backend.pullRequestStatus.mockResolvedValue(OPEN);
    backend.requestAbilities.mockResolvedValue(requestAbilities({ supported: true, hasToken: true, merge: true, comment: true }));
    backend.reviewThreads.mockResolvedValue({
      supported: true,
      found: true,
      number: 7,
      url: '',
      name: 'pull request',
      threads: [{ id: '20', path: 'internal/a.go', line: 12, endLine: 0, side: 'new', code: '', resolved: false, outdated: false, comments: [] }],
    });
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  async function render(): Promise<HTMLElement> {

    const fixture = TestBed.createComponent(Host);

    await fixture.whenStable();

    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.querySelector('.request__title')).not.toBeNull());
    // De knoppen komen als de forge zegt wat hij toelaat.
    await vi.waitFor(() => expect(backend.requestAbilities).toHaveBeenCalled());
    await fixture.whenStable();

    return root;
  }

  function button(scope: ParentNode, label: string): HTMLButtonElement {

    const found = [...scope.querySelectorAll('button')].find((candidate) => candidate.textContent?.trim() === label);

    if (found === undefined) {
      throw new Error(`No button ${label}`);
    }

    return found;
  }

  const dialog = (): HTMLElement => (document.querySelector('.cdk-overlay-container') ?? document.body);

  /** Typt in het veld van de dialoog en wacht tot de bevestigknop `confirm` aan staat. */
  async function type(text: string, confirm: string): Promise<void> {

    const field = dialog().querySelector('textarea') as HTMLTextAreaElement;

    field.value = text;
    field.dispatchEvent(new Event('input'));

    await vi.waitFor(() => expect(button(dialog(), confirm).disabled).toBe(false));
  }

  it('zet een reactie pas na een bevestiging die zegt waar hij komt, en niet leeg', async () => {
    const root = await render();

    button(root, 'Comment…').click();
    await vi.waitFor(() => expect(dialog().querySelector('.dialog__message')?.textContent).toBeTruthy());

    expect(dialog().querySelector('.dialog__message')?.textContent).toContain('Post a comment under pull request #7 "Add retries" on codeberg.org/team/app.');
    expect(button(dialog(), 'Post comment').disabled).toBe(true);

    await type('  Looks good.  ', 'Post comment');
    button(dialog(), 'Post comment').click();

    await vi.waitFor(() => expect(backend.commentOnRequest).toHaveBeenCalledWith(REPOSITORY.root, 7, 'Looks good.'));
    await vi.waitFor(() => expect(lastSuccessText()).toContain('Posted your comment under pull request #7 on codeberg.org/team/app.'));
  });

  it('plaatst niets als de gebruiker annuleert', async () => {
    const root = await render();

    button(root, 'Comment…').click();
    await vi.waitFor(() => expect(dialog().querySelector('.dialog__message')?.textContent).toBeTruthy());
    button(dialog(), 'Cancel').click();

    expect(backend.commentOnRequest).not.toHaveBeenCalled();
  });

  it('toont de weigering van de forge, met het recht dat het token mist', async () => {
    backend.commentOnRequest.mockRejectedValue(new AppError('forge_rejected', 'The token is not allowed to comment on this pull request. It needs the "write:issue" scope.'));
    const root = await render();

    button(root, 'Comment…').click();
    await vi.waitFor(() => expect(dialog().querySelector('.dialog__message')?.textContent).toBeTruthy());
    await type('Hello', 'Post comment');
    button(dialog(), 'Post comment').click();

    await vi.waitFor(() => expect(lastErrorText()).toContain('write:issue'));
  });

  it('antwoordt op een gesprek met de plek in de bevestiging', async () => {
    const root = await render();

    button(root, 'Comments').click();
    await vi.waitFor(() => expect(root.querySelector('.comments__thread')).not.toBeNull());
    button(root, 'Reply…').click();
    await vi.waitFor(() => expect(dialog().querySelector('.dialog__message')?.textContent).toBeTruthy());

    expect(dialog().querySelector('.dialog__message')?.textContent).toContain('internal/a.go, line 12');
    await type('Fixed.', 'Post reply');
    button(dialog(), 'Post reply').click();

    await vi.waitFor(() => expect(backend.replyToThread).toHaveBeenCalledWith(REPOSITORY.root, 7, '20', 'Fixed.'));
  });

  it('toont geen knoppen om te reageren als de forge het niet toelaat', async () => {
    backend.requestAbilities.mockResolvedValue(requestAbilities({ supported: true, hasToken: true, comment: false }));
    const root = await render();

    button(root, 'Comments').click();
    await vi.waitFor(() => expect(root.querySelector('.comments__thread')).not.toBeNull());

    expect([...root.querySelectorAll('button')].map((candidate) => candidate.textContent?.trim())).not.toContain('Comment…');
    expect([...root.querySelectorAll('button')].map((candidate) => candidate.textContent?.trim())).not.toContain('Reply…');
  });
});
