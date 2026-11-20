import { Dialog } from '@angular/cdk/dialog';
import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { editIssueTrackers } from './issue-trackers-dialog';

describe('IssueTrackersDialog', () => {
  let backend: FakeBackend;

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  beforeEach(async () => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
  });

  function type(input: HTMLInputElement, value: string): void {

    input.value = value;
    input.dispatchEvent(new Event('input'));
  }

  async function open(): Promise<{ result: Promise<boolean>; form: HTMLFormElement }> {

    const result = editIssueTrackers(TestBed.inject(Dialog));
    const form = await vi.waitFor(() => {
      const found = document.querySelector<HTMLFormElement>('.trackers');

      expect(found?.querySelector('.trackers__prefix')).not.toBeNull();

      return found as HTMLFormElement;
    });

    return { result, form };
  }

  it('bewaart de ingevulde regels en sluit', async () => {
    const { result, form } = await open();

    type(form.querySelector<HTMLInputElement>('[aria-label="Prefix 1"]') as HTMLInputElement, 'PROJ');
    type(form.querySelector<HTMLInputElement>('[aria-label="Address 1"]') as HTMLInputElement, 'https://jira.example/browse/{id}');
    form.requestSubmit();

    await expect(result).resolves.toBe(true);
    expect(backend.saveIssueTrackers).toHaveBeenCalledWith(REPOSITORY.root, [{ prefix: 'PROJ', url: 'https://jira.example/browse/{id}' }]);
  });

  it('blijft open met de invoer en de reden als de backend een regel weigert', async () => {
    backend.saveIssueTrackers.mockRejectedValue(new AppError('invalid_argument', 'the address for PROJ must contain {id} once'));
    const { form } = await open();

    type(form.querySelector<HTMLInputElement>('[aria-label="Prefix 1"]') as HTMLInputElement, 'PROJ');
    type(form.querySelector<HTMLInputElement>('[aria-label="Address 1"]') as HTMLInputElement, 'https://jira.example/browse/');
    form.requestSubmit();

    await vi.waitFor(() => expect(document.querySelector('.dialog__error')?.textContent).toContain('the address for PROJ must contain {id} once'));
    expect(form.querySelector<HTMLInputElement>('[aria-label="Address 1"]')?.value).toBe('https://jira.example/browse/');
  });

  it('voegt een regel toe en haalt een regel weg', async () => {
    const { form } = await open();

    expect(form.querySelectorAll('.trackers__prefix').length).toBe(1);
    Array.from(form.querySelectorAll<HTMLButtonElement>('button')).find((b) => b.textContent?.includes('Add tracker'))?.click();
    await vi.waitFor(() => expect(form.querySelectorAll('.trackers__prefix').length).toBe(2));

    form.querySelector<HTMLButtonElement>('[aria-label="Remove tracker 1"]')?.click();
    await vi.waitFor(() => expect(form.querySelectorAll('.trackers__prefix').length).toBe(1));
  });
});
