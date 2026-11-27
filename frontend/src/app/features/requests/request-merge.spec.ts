import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { MergeOptionsInfo } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY, requestAbilities, requestInfo } from '../../testing/fake-backend';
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
  headSha: 'abc123',
  where: 'codeberg.org/team/app',
});

const OPTIONS: MergeOptionsInfo = {
  supported: true,
  name: 'pull request',
  where: 'codeberg.org/team/app',
  hasToken: true,
  default: 'squash',
  note: '',
  methods: [
    { id: 'merge', label: 'Merge commit', description: 'Keep all commits.' },
    { id: 'squash', label: 'Squash and merge', description: 'Combine all commits into one.' },
  ],
};

describe('Merge… in RequestStatus', () => {
  let backend: FakeBackend;

  beforeEach(async () => {
    backend = createFakeBackend();
    backend.pullRequestStatus.mockResolvedValue(OPEN);
    backend.mergeOptions.mockResolvedValue(OPTIONS);
    backend.requestAbilities.mockResolvedValue(requestAbilities({ supported: true, hasToken: true, merge: true, comment: true }));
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

  it('vraagt eerst een bevestiging die zegt wat er gebeurt en waar, en merget daarna met de gekozen manier', async () => {
    backend.mergeRequest.mockResolvedValue({ merged: true, sha: 'def', name: 'pull request' });
    const root = await render();

    button(root, 'Merge…').click();
    await vi.waitFor(() => expect(dialog().querySelector('.dialog__message')?.textContent).toBeTruthy());

    expect(backend.mergeRequest).not.toHaveBeenCalled();
    expect(dialog().querySelector('.dialog__message')?.textContent).toContain('Merge pull request #7 "Add retries" (agent/retry into main) on codeberg.org/team/app.');
    expect([...dialog().querySelectorAll('strong')].map((label) => label.textContent)).toEqual(['Merge commit', 'Squash and merge']);
    expect((dialog().querySelector('input[type=radio]:checked') as HTMLInputElement).value).toBe('squash');

    button(dialog(), 'Merge').click();
    await vi.waitFor(() => expect(backend.mergeRequest).toHaveBeenCalledWith(REPOSITORY.root, 7, 'squash', 'abc123'));
  });

  it('biedt alleen de manieren aan die de forge toestaat', async () => {
    backend.mergeOptions.mockResolvedValue({ ...OPTIONS, methods: [OPTIONS.methods[0]], default: '' });
    const root = await render();

    button(root, 'Merge…').click();
    await vi.waitFor(() => expect(dialog().querySelector('.dialog__message')?.textContent).toBeTruthy());

    expect(dialog().querySelectorAll('input[type=radio]')).toHaveLength(1);
  });

  it('doet niets als de gebruiker annuleert', async () => {
    const root = await render();

    button(root, 'Merge…').click();
    await vi.waitFor(() => expect(dialog().querySelector('.dialog__message')?.textContent).toBeTruthy());
    button(dialog(), 'Cancel').click();
    await vi.waitFor(() => expect(dialog().querySelector('.dialog__title')).toBeNull());

    expect(backend.mergeRequest).not.toHaveBeenCalled();
  });

  it('biedt na het mergen aan de branch op te ruimen, en ruimt alleen op wat de gebruiker laat staan', async () => {
    backend.mergeRequest.mockResolvedValue({ merged: true, sha: 'def', name: 'pull request' });
    backend.deleteBranches.mockResolvedValue({ deleted: ['agent/retry'], failed: [] });
    const root = await render();

    button(root, 'Merge…').click();
    await vi.waitFor(() => expect(dialog().querySelector('.dialog__message')?.textContent).toBeTruthy());
    button(dialog(), 'Merge').click();

    await vi.waitFor(() => expect(dialog().textContent).toContain('Clean up the branch?'));
    const boxes = dialog().querySelectorAll<HTMLInputElement>('input[type=checkbox]');

    expect(boxes).toHaveLength(2);
    expect(dialog().textContent).toContain('Remove agent/retry on codeberg.org/team/app');
    boxes[1].click();
    button(dialog(), 'Remove').click();

    await vi.waitFor(() => expect(backend.deleteRequestBranch).toHaveBeenCalledWith(REPOSITORY.root, 'agent/retry'));
    expect(backend.deleteBranches).not.toHaveBeenCalled();
    await vi.waitFor(() => expect(root.textContent).toContain('Merged pull request #7'));
  });

  it('toont de reden van de forge bij een weigering, niet alleen "mislukt"', async () => {
    backend.mergeRequest.mockRejectedValue(new AppError('forge_rejected', 'A required review is missing. The forge says: 1 of 2 approvals granted.'));
    const root = await render();

    button(root, 'Merge…').click();
    await vi.waitFor(() => expect(dialog().querySelector('.dialog__message')?.textContent).toBeTruthy());
    button(dialog(), 'Merge').click();

    await vi.waitFor(() => expect(root.querySelector('.request__line--error')?.textContent).toContain('A required review is missing'));
    expect(root.querySelector('.request__line--error')?.textContent).toContain('1 of 2 approvals granted');
  });

  it('zegt dat de app geen token heeft, zonder iets te vragen', async () => {
    backend.mergeOptions.mockResolvedValue({ ...OPTIONS, hasToken: false });
    const root = await render();

    button(root, 'Merge…').click();

    await vi.waitFor(() => expect(root.querySelector('.request__line--error')?.textContent).toContain('no token'));
    expect(dialog().querySelector('.dialog__title')).toBeNull();
  });

  it('merget geen concept, en toont de knop niet bij een gemergede request', async () => {
    backend.pullRequestStatus.mockResolvedValue({ ...OPEN, draft: true });
    const draft = await render();

    expect(button(draft, 'Merge…').disabled).toBe(true);

    TestBed.resetTestingModule();
    backend = createFakeBackend();
    backend.pullRequestStatus.mockResolvedValue({ ...OPEN, state: 'merged' });
    backend.requestAbilities.mockResolvedValue(requestAbilities({ supported: true, hasToken: true, merge: true, comment: true }));
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const merged = await render();

    expect([...merged.querySelectorAll('button')].some((candidate) => candidate.textContent?.trim() === 'Merge…')).toBe(false);
  });
});
