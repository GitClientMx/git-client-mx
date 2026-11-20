import { TestBed } from '@angular/core/testing';

import { OperationStore } from '../../core/state/operation-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { FailedPickKind } from '../../core/wails/backend';
import { createFakeBackend, failedPick, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { FailedPickActions } from './failed-pick-actions';

const HASH = 'abc1234'.padEnd(40, '0');

describe('FailedPickActions', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    TestBed.tick();

    const fixture = TestBed.createComponent(FailedPickActions);

    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  /** Doet een revert die mislukt met `code`, en wacht tot de weergave bijgewerkt is. */
  async function failRevert(code: 'signing_key_missing' | 'conflict' | 'unknown'): Promise<void> {

    backend.revert.mockRejectedValue(new AppError(code, ''));

    await TestBed.inject(OperationStore).revert(HASH);
    TestBed.tick();
  }

  function labels(root: ParentNode): string[] {

    return [...root.querySelectorAll('button')].map((b) => b.textContent?.trim() ?? '');
  }

  it('is leeg zolang er geen mislukte revert is', async () => {
    const root = await render();

    expect(labels(root)).toEqual([]);
  });

  it('biedt opnieuw proberen en weggooien aan na een mislukte ondertekening', async () => {
    backend.failedPick.mockResolvedValue(failedPick({ kind: FailedPickKind.FailedPickRevert, hash: HASH, subject: 'Werk op feature' }));

    const root = await render();

    await failRevert('signing_key_missing');
    await vi.waitFor(() => expect(backend.failedPick).toHaveBeenCalledWith(REPOSITORY.root));
    TestBed.tick();

    expect(labels(root)).toEqual(['Try again', 'Discard changes']);
    expect(root.querySelector('button')?.getAttribute('title')).toContain('"Werk op feature"');
  });

  it('vraagt de backend alleen bij een fout van het ondertekenen', async () => {
    const root = await render();

    await failRevert('unknown');

    expect(backend.failedPick).not.toHaveBeenCalled();
    expect(labels(root)).toEqual([]);
  });

  it('toont niets als de backend niet zeker weet dat de wijzigingen van de revert zijn', async () => {
    // Een lege hash: er stond al iets anders in de werkmap, of er is sindsdien iets veranderd.
    const root = await render();

    await failRevert('signing_key_missing');
    await vi.waitFor(() => expect(backend.failedPick).toHaveBeenCalled());
    TestBed.tick();

    expect(labels(root)).toEqual([]);
  });

  it('gooit de wijzigingen weg en verbergt de knoppen', async () => {
    backend.failedPick.mockResolvedValue(failedPick({ kind: FailedPickKind.FailedPickRevert, hash: HASH, subject: 'x' }));

    const root = await render();

    await failRevert('signing_key_missing');
    await vi.waitFor(() => expect(labels(root)).toContain('Discard changes'));

    [...root.querySelectorAll('button')].find((b) => b.textContent?.trim() === 'Discard changes')?.click();

    await vi.waitFor(() => expect(backend.discardFailedPick).toHaveBeenCalledWith(REPOSITORY.root));
    await vi.waitFor(() => expect(labels(root)).toEqual([]));
    expect(backend.retryFailedPick).not.toHaveBeenCalled();
  });

  it('probeert de revert opnieuw, en laat de knoppen staan als het weer mislukt', async () => {
    backend.failedPick.mockResolvedValue(failedPick({ kind: FailedPickKind.FailedPickRevert, hash: HASH, subject: 'x' }));
    backend.retryFailedPick.mockRejectedValue(new AppError('signing_key_missing', ''));

    const root = await render();

    await failRevert('signing_key_missing');
    await vi.waitFor(() => expect(labels(root)).toContain('Try again'));

    [...root.querySelectorAll('button')].find((b) => b.textContent?.trim() === 'Try again')?.click();

    await vi.waitFor(() => expect(backend.retryFailedPick).toHaveBeenCalledWith(REPOSITORY.root));
    await vi.waitFor(() => expect(backend.failedPick).toHaveBeenCalledTimes(2));
    await vi.waitFor(() => expect(labels(root)).toEqual(['Try again', 'Discard changes']));
  });
});
