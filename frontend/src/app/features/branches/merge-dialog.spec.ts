import { Dialog } from '@angular/cdk/dialog';
import { TestBed } from '@angular/core/testing';

import { createFakeBackend, provideFakeBackend } from '../../testing/fake-backend';
import { confirmMerge } from './merge-dialog';

describe('MergeDialog', () => {
  beforeEach(() => TestBed.configureTestingModule({ providers: [provideFakeBackend(createFakeBackend())] }));

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  function mergeButton(): HTMLButtonElement | undefined {

    return [...document.querySelectorAll<HTMLButtonElement>('app-merge-dialog button')].find((b) => b.textContent?.trim() === 'Merge');
  }

  it('laat de merge standaard bij een conflict stoppen', async () => {
    const choice = confirmMerge(TestBed.inject(Dialog), 'feature', 'main');

    await vi.waitFor(() => expect(mergeButton()).toBeDefined());
    mergeButton()?.click();

    expect(await choice).toEqual({ noFF: false });
  });

  it('geeft de gekozen kant mee en zegt dat de andere regels wegvallen', async () => {
    const choice = confirmMerge(TestBed.inject(Dialog), 'feature', 'main');

    await vi.waitFor(() => expect(mergeButton()).toBeDefined());

    const select = document.querySelector<HTMLSelectElement>('#merge-favor');

    if (select !== null) {
      select.value = 'theirs';
      select.dispatchEvent(new Event('change'));
    }

    await vi.waitFor(() => expect(document.querySelector('.merge__favor-warning')?.textContent).toContain('dropped'));
    mergeButton()?.click();

    expect(await choice).toEqual({ noFF: false, favor: 'theirs' });
  });
});
