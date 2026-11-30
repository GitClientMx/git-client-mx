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
  headSha: 'abc1234567',
  where: 'codeberg.org/team/app',
});

describe('Approve… and Request changes… in RequestStatus', () => {
  let backend: FakeBackend;

  beforeEach(async () => {
    backend = createFakeBackend();
    backend.pullRequestStatus.mockResolvedValue(OPEN);
    backend.requestAbilities.mockResolvedValue(requestAbilities({ supported: true, hasToken: true, approve: true, requestChanges: true }));
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  async function render(): Promise<HTMLElement> {

    const fixture = TestBed.createComponent(Host);

    await fixture.whenStable();

    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.querySelector('.request__title')).not.toBeNull());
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

  const labels = (root: HTMLElement): (string | undefined)[] => {

    return [...root.querySelectorAll('button')].map((candidate) => candidate.textContent?.trim());
  };
  const dialog = (): HTMLElement => (document.querySelector('.cdk-overlay-container') ?? document.body);

  it('keurt goed na een bevestiging die zegt wat er gebeurt, met de tip die de gebruiker zag', async () => {
    const root = await render();

    button(root, 'Approve…').click();
    await vi.waitFor(() => expect(dialog().querySelector('.dialog__message')?.textContent).toBeTruthy());

    expect(dialog().querySelector('.dialog__message')?.textContent).toContain('Approve pull request #7 "Add retries" on codeberg.org/team/app');
    expect(dialog().querySelector('.dialog__message')?.textContent).toContain('abc1234');
    expect(backend.reviewRequest).not.toHaveBeenCalled();

    button(dialog(), 'Approve').click();

    await vi.waitFor(() => expect(backend.reviewRequest).toHaveBeenCalledWith(REPOSITORY.root, 7, 'approve', '', 'abc1234567'));
    await vi.waitFor(() => expect(lastSuccessText()).toContain('Approved pull request #7'));
  });

  it('vraagt om wijzigingen alleen met een toelichting', async () => {
    const root = await render();

    button(root, 'Request changes…').click();
    await vi.waitFor(() => expect(dialog().querySelector('.dialog__message')?.textContent).toBeTruthy());

    expect(button(dialog(), 'Request changes').disabled).toBe(true);

    const field = dialog().querySelector('textarea') as HTMLTextAreaElement;

    field.value = 'Add a test for the 503 case.';
    field.dispatchEvent(new Event('input'));
    await vi.waitFor(() => expect(button(dialog(), 'Request changes').disabled).toBe(false));
    button(dialog(), 'Request changes').click();

    await vi.waitFor(() => expect(backend.reviewRequest).toHaveBeenCalledWith(REPOSITORY.root, 7, 'changes', 'Add a test for the 503 case.', 'abc1234567'));
  });

  it('toont de reden van de forge bij een weigering, zoals een eigen request', async () => {
    backend.reviewRequest.mockRejectedValue(new AppError('forge_rejected', 'Can not approve your own pull request'));
    const root = await render();

    button(root, 'Approve…').click();
    await vi.waitFor(() => expect(dialog().querySelector('.dialog__message')?.textContent).toBeTruthy());
    button(dialog(), 'Approve').click();

    await vi.waitFor(() => expect(lastErrorText()).toContain('Can not approve your own pull request'));
  });

  it('zegt bij een forge zonder Request changes dat dat niet kan, en toont de knop niet', async () => {
    backend.requestAbilities.mockResolvedValue(requestAbilities({
      supported: true,
      hasToken: true,
      approve: true,
      requestChanges: false,
      limits: ['GitLab has no Request changes in its API, so the app cannot send it. Leave a comment instead, or use the website.'],
    }));
    const root = await render();

    expect(labels(root)).toContain('Approve…');
    expect(labels(root)).not.toContain('Request changes…');
    expect(root.textContent).toContain('GitLab has no Request changes in its API');
  });

  it('toont geen oordeelknoppen bij een gemergede request', async () => {
    backend.pullRequestStatus.mockResolvedValue({ ...OPEN, state: 'merged' });
    const root = await render();

    expect(labels(root)).not.toContain('Approve…');
    expect(labels(root)).not.toContain('Request changes…');
  });
});
