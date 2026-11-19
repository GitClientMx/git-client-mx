import { Dialog } from '@angular/cdk/dialog';
import { ApplicationRef } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { signingConfig, signingInfo, sshSigningInfo } from '../../testing/fake-signing';
import { askCreateTag, CreateTagResult } from './create-tag-dialog';

describe('CreateTagDialog', () => {
  let backend: FakeBackend;

  beforeEach(async () => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  /** Opent de dialoog; het antwoord zit in een object, anders wacht `await` tot hij sluit. */
  async function open(): Promise<{ answer: Promise<CreateTagResult | null> }> {

    const answer = askCreateTag(TestBed.inject(Dialog), { commit: 'abc1234' });

    await vi.waitFor(() => expect(form()).not.toBeNull());
    await TestBed.inject(ApplicationRef).whenStable();

    return { answer };
  }

  function form(): HTMLFormElement | null {

    return document.querySelector<HTMLFormElement>('.dialog');
  }

  function signBox(): HTMLInputElement | null {

    return form()?.querySelector<HTMLInputElement>('input[type="checkbox"]') ?? null;
  }

  function create(): HTMLButtonElement {

    return form()?.querySelector<HTMLButtonElement>('button[type="submit"]') as HTMLButtonElement;
  }

  async function type(selector: string, text: string): Promise<void> {

    const field = form()?.querySelector<HTMLInputElement | HTMLTextAreaElement>(selector) as HTMLInputElement | HTMLTextAreaElement;

    field.value = text;
    field.dispatchEvent(new Event('input'));
    await TestBed.inject(ApplicationRef).whenStable();
  }

  it('maakt zonder bericht een lichte tag', async () => {
    const { answer } = await open();

    expect(create().disabled).toBe(true);

    await type('#tag-name', ' v1.2.0 ');

    expect(create().disabled).toBe(false);

    form()?.requestSubmit();

    await expect(answer).resolves.toEqual({ name: 'v1.2.0', message: '', sign: false });
  });

  it('zonder sleutel is er geen vinkje, maar wel een uitleg', async () => {
    backend.signing.mockResolvedValue(signingInfo());

    await open();
    await vi.waitFor(() => expect(form()?.textContent).toContain('To sign tags, choose a signing key'));

    expect(signBox()).toBeNull();
  });

  it('met een sleutel die niet te lezen is, kan niet ondertekend worden', async () => {
    backend.signing.mockResolvedValue(sshSigningInfo({ keyProblem: 'missing' }));

    await open();
    await vi.waitFor(() => expect(form()?.textContent).toContain('To sign tags, choose a signing key'));

    expect(signBox()).toBeNull();
  });

  it('staat aan voor wie commits ondertekent, en vraagt dan een bericht', async () => {
    backend.signing.mockResolvedValue(sshSigningInfo());

    const { answer } = await open();

    await vi.waitFor(() => expect(signBox()).not.toBeNull());

    expect(signBox()?.checked).toBe(true);
    expect(form()?.textContent).toContain('Sign with your SSH key "id_ed25519"');

    // Een naam alleen is niet genoeg: een ondertekende tag heeft een bericht.
    await type('#tag-name', 'v1.2.0');

    expect(create().disabled).toBe(true);
    expect(form()?.querySelector('label[for="tag-message"]')?.textContent).not.toContain('optional');

    await type('#tag-message', 'Release 1.2.0');

    expect(create().disabled).toBe(false);

    form()?.requestSubmit();

    await expect(answer).resolves.toEqual({ name: 'v1.2.0', message: 'Release 1.2.0', sign: true });
  });

  it('laat het vinkje uit als commits niet ondertekend worden, maar de sleutel er wel is', async () => {
    const local = signingConfig({ format: 'ssh', key: 'C:/Users/jan/.ssh/id_ed25519.pub' });

    backend.signing.mockResolvedValue(sshSigningInfo({ local, effective: local, method: signingInfo().method }));

    const { answer } = await open();

    await vi.waitFor(() => expect(signBox()).not.toBeNull());

    expect(signBox()?.checked).toBe(false);

    // Met een bericht en zonder vinkje: geannoteerd, niet ondertekend.
    await type('#tag-name', 'v1.2.0');
    await type('#tag-message', 'Release');
    form()?.requestSubmit();

    await expect(answer).resolves.toEqual({ name: 'v1.2.0', message: 'Release', sign: false });
  });

  it('annuleren geeft null', async () => {
    const { answer } = await open();

    form()?.querySelector<HTMLButtonElement>('button[type="button"]')?.click();

    await expect(answer).resolves.toBeNull();
  });
});
