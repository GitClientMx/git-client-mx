import { Dialog } from '@angular/cdk/dialog';
import { TestBed } from '@angular/core/testing';

import { IssueStore } from '../../core/state/issue-store';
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
    expect(backend.saveIssueTrackers).toHaveBeenCalledWith(REPOSITORY.root, [
      { prefix: 'PROJ', url: 'https://jira.example/browse/{id}', kind: '', base: '', email: '', allowPrivate: false, token: '', hasToken: false },
    ]);
  });

  function choose(form: HTMLFormElement, label: string, value: string): void {

    const select = form.querySelector<HTMLSelectElement>(`[aria-label="${label}"]`) as HTMLSelectElement;

    select.value = value;
    select.dispatchEvent(new Event('change'));
  }

  function field(form: HTMLFormElement, label: string): HTMLInputElement | null {

    return form.querySelector<HTMLInputElement>(`[aria-label="${label}"]`);
  }

  it('toont bij Jira Cloud het adres, het e-mailadres en de sleutel, en stuurt ze mee', async () => {
    const { result, form } = await open();

    type(field(form, 'Prefix 1') as HTMLInputElement, 'PROJ');
    type(field(form, 'Address 1') as HTMLInputElement, 'https://acme.atlassian.net/browse/{id}');
    expect(field(form, 'Key 1')).toBeNull();

    choose(form, 'Connection 1', 'jira-cloud');
    await vi.waitFor(() => expect(field(form, 'Key 1')).not.toBeNull());
    expect(field(form, 'Key 1')?.type).toBe('password');
    type(field(form, 'Jira address 1') as HTMLInputElement, 'https://acme.atlassian.net');
    type(field(form, 'E-mail 1') as HTMLInputElement, 'jan@example.org');
    type(field(form, 'Key 1') as HTMLInputElement, 'api-token');
    form.requestSubmit();

    await expect(result).resolves.toBe(true);
    expect(backend.saveIssueTrackers).toHaveBeenCalledWith(REPOSITORY.root, [
      {
        prefix: 'PROJ', url: 'https://acme.atlassian.net/browse/{id}', kind: 'jira-cloud', base: 'https://acme.atlassian.net', email: 'jan@example.org',
        allowPrivate: false, token: 'api-token', hasToken: false,
      },
    ]);
  });

  it('vraagt voor Linear alleen een sleutel, zonder adres of keuze voor het eigen netwerk', async () => {
    const { form } = await open();

    choose(form, 'Connection 1', 'linear');
    await vi.waitFor(() => expect(field(form, 'Key 1')).not.toBeNull());

    expect(field(form, 'Jira address 1')).toBeNull();
    expect(field(form, 'E-mail 1')).toBeNull();
    expect(field(form, 'Own network 1')).toBeNull();
  });

  it('toont nooit een bewaarde sleutel, alleen dat er een staat, en laat hem leeg staan bij opslaan', async () => {
    await TestBed.inject(IssueStore).save([
      { prefix: 'OPS', url: 'https://x/{id}', kind: 'jira-dc', base: 'https://jira.example', email: '', allowPrivate: false, token: '', hasToken: true },
    ]);
    const { result, form } = await open();

    expect(field(form, 'Key 1')?.value).toBe('');
    expect(field(form, 'Key 1')?.placeholder).toContain('Saved');
    form.requestSubmit();

    await expect(result).resolves.toBe(true);
    expect(backend.saveIssueTrackers).toHaveBeenLastCalledWith(REPOSITORY.root, [expect.objectContaining({ prefix: 'OPS', token: '', hasToken: true })]);
  });

  it('vraagt een bevestiging die zegt waar de app heen gaat voor een server op het eigen netwerk, en bewaart niets bij Cancel', async () => {
    const { form } = await open();

    type(field(form, 'Prefix 1') as HTMLInputElement, 'OPS');
    type(field(form, 'Address 1') as HTMLInputElement, 'https://x/{id}');
    choose(form, 'Connection 1', 'jira-dc');
    await vi.waitFor(() => expect(field(form, 'Own network 1')).not.toBeNull());
    type(field(form, 'Jira address 1') as HTMLInputElement, 'https://10.0.0.5');
    (field(form, 'Own network 1') as HTMLInputElement).click();
    backend.saveIssueTrackers.mockClear();
    form.requestSubmit();

    const message = await vi.waitFor(() => {
      const found = document.querySelector('#confirm-message');

      expect(found?.textContent).toContain('10.0.0.5');

      return found?.textContent ?? '';
    });
    expect(message).toContain('https://10.0.0.5');
    expect(message).toContain('OPS');

    document.querySelector<HTMLButtonElement>('.confirm .dialog__actions button')?.click();
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(backend.saveIssueTrackers).not.toHaveBeenCalled();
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
