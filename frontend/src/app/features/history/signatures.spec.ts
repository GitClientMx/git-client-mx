import { TestBed } from '@angular/core/testing';
import { Router } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { SignatureReason, SignatureState } from '../../core/wails/backend';
import { createFakeBackend, entry, FakeBackend, page, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { signature } from '../../testing/fake-signing';
import { HistoryPage } from './history-page';

/** Ondertekende commits in Historie: een schildje in de lijst, en meer in de details. */
describe('Historie: handtekeningen', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    // jsdom rekent geen layout uit; zonder hoogte tekent virtual scroll geen enkele rij.
    vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(600);
    backend = createFakeBackend();
    backend.log.mockResolvedValue(
      page([
        entry('aaaaaaa1', { subject: 'Geverifieerd' }),
        entry('bbbbbbb2', { subject: 'Niet geverifieerd' }),
        entry('ccccccc3', { subject: 'Kapot' }),
        entry('ddddddd4', { subject: 'Niet ondertekend' }),
      ]),
    );
    backend.signatures.mockResolvedValue({
      aaaaaaa1: signature(),
      bbbbbbb2: signature({ state: SignatureState.SignatureUnverified, reason: SignatureReason.ReasonNoAllowedSigners, signer: '' }),
      ccccccc3: signature({ state: SignatureState.SignatureBad, ownKey: '' }),
    });
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(HistoryPage);

    await vi.waitFor(() => expect(backend.log).toHaveBeenCalled());
    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  function mark(root: HTMLElement, hash: string): Element | null {

    return root.querySelector(`[data-hash="${hash}"] app-signature-mark`);
  }

  it('toont bij de commits in beeld of ze ondertekend en geverifieerd zijn', async () => {
    const root = await render();

    await vi.waitFor(() => expect(backend.signatures).toHaveBeenCalledWith(REPOSITORY.root, ['aaaaaaa1', 'bbbbbbb2', 'ccccccc3', 'ddddddd4']));
    await vi.waitFor(() => expect(mark(root, 'aaaaaaa1')).not.toBeNull());

    expect(mark(root, 'aaaaaaa1')?.getAttribute('aria-label')).toBe('Signed and verified by jan@example.invalid');
    expect(mark(root, 'aaaaaaa1')?.classList).toContain('signature--verified');
    expect(mark(root, 'bbbbbbb2')?.getAttribute('title')).toBe('Signed, not verified');
    expect(mark(root, 'ccccccc3')?.getAttribute('aria-label')).toBe('Bad signature');
    expect(mark(root, 'ccccccc3')?.classList).toContain('signature--bad');
    expect(mark(root, 'ddddddd4')).toBeNull();
  });

  it('legt in de details uit wat er met de handtekening is, en biedt verificatie aan', async () => {
    const root = await render();
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);

    await vi.waitFor(() => expect(root.querySelector('[data-hash="bbbbbbb2"]')).not.toBeNull());
    root.querySelector<HTMLElement>('[data-hash="bbbbbbb2"] .commit__subject')?.click();

    const details = (): Element | null => root.querySelector('app-signature-details');

    await vi.waitFor(() => expect(details()?.textContent).toContain('Signed, not verified'));

    const text = details()?.textContent ?? '';

    expect(text).toContain('SSH');
    expect(text).toContain('SHA256:abcdefghijklmnopqrstuvwxyz0123456789ABCDEFG');
    expect(text).toContain('(your key id_ed25519)');
    expect(text).toContain('allowed signers file');

    const setUp = [...(details()?.querySelectorAll('button') ?? [])].find((b) => b.textContent?.includes('Set up verification'));

    setUp?.click();
    expect(navigate).toHaveBeenCalledWith(['/settings'], { queryParams: { section: 'signing' } });
  });

  it('toont bij een geverifieerde commit wie ondertekende, en niets bij een commit zonder handtekening', async () => {
    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('[data-hash="aaaaaaa1"]')).not.toBeNull());
    root.querySelector<HTMLElement>('[data-hash="aaaaaaa1"] .commit__subject')?.click();
    await vi.waitFor(() => expect(root.querySelector('app-signature-details')?.textContent).toContain('Signed and verified by jan@example.invalid'));
    expect(root.querySelector('app-signature-details button')).toBeNull();

    root.querySelector<HTMLElement>('[data-hash="ddddddd4"] .commit__subject')?.click();
    await vi.waitFor(() => expect(backend.commitDetails).toHaveBeenLastCalledWith(REPOSITORY.root, 'ddddddd4'));
    await vi.waitFor(() => expect(root.querySelector('app-signature-details')?.textContent?.trim() ?? '').toBe(''));
  });
});
