import { Dialog } from '@angular/cdk/dialog';
import { ApplicationRef } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { AppError } from '../../core/wails/app-error';
import { createFakeBackend, FakeBackend, provideFakeBackend } from '../../testing/fake-backend';
import { healthReport } from '../../testing/fake-health';
import { checkHealth } from './health-dialog';

const ROOT = 'C:\\code\\repo';
const LONG = { paths: [{ path: 'diep/pad.txt', length: 270 }], count: 1 };

describe('HealthDialog', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  /** Opent de dialoog en wacht tot de eerste controle er staat. */
  async function open(): Promise<{ closed: Promise<void> }> {

    const closed = checkHealth(TestBed.inject(Dialog), { root: ROOT, name: 'repo' });

    // De dialoog laadt pas bij het openen (een dynamische import): wacht tot hij er echt staat.
    await vi.waitFor(() => expect(dialog()?.querySelector('.health__checks, [role="alert"]') ?? null).not.toBeNull());
    await settle();

    return { closed };
  }

  function settle(): Promise<void> {

    return TestBed.inject(ApplicationRef).whenStable();
  }

  function dialog(): HTMLElement | null {

    return document.querySelector<HTMLElement>('.health');
  }

  function text(): string {

    return dialog()?.textContent?.replace(/\s+/g, ' ') ?? '';
  }

  function check(id: string): HTMLElement | null {

    return dialog()?.querySelector<HTMLElement>(`[data-check="${id}"]`) ?? null;
  }

  function button(label: string): HTMLButtonElement | undefined {

    return [...(dialog()?.querySelectorAll<HTMLButtonElement>('button') ?? [])].find((b) => b.textContent?.trim() === label);
  }

  async function click(label: string): Promise<void> {

    const target = button(label);

    expect(target, `knop ${label}`).toBeDefined();
    target?.click();
    await settle();
  }

  it('controleert de repository en meldt als alles in orde is', async () => {
    const { closed } = await open();

    expect(backend.checkHealth).toHaveBeenCalledWith(ROOT);
    expect(text()).toContain('repo checks out well on Windows, macOS and Linux. 12 files checked.');
    expect(check('lineEndings')?.textContent).toContain('core.autocrlf = true · system');
    expect(dialog()?.querySelectorAll('.check')).toHaveLength(7);
    expect(dialog()?.querySelectorAll('.check__badge--ok')).toHaveLength(7);
    // Wat in orde is, heeft geen lijst en geen knoppen.
    expect(dialog()?.querySelector('.check__items')).toBeNull();
    expect(button('Turn on long paths')).toBeUndefined();

    await click('Close');
    await expect(closed).resolves.toBeUndefined();
    expect(dialog()).toBeNull();
  });

  it('toont per controle de uitleg en de paden', async () => {
    backend.checkHealth.mockResolvedValue(
      healthReport({ caseCollisions: { groups: [{ paths: ['Docs/', 'docs/'] }], count: 1 }, largeFiles: { files: [{ path: 'video.bin', size: 50 * 1024 * 1024, binary: true }], count: 1 } }),
    );

    await open();

    expect(text()).toContain('2 things stop repo from checking out well everywhere.');
    expect(check('caseCollisions')?.textContent).toContain('Docs/');
    expect(check('caseCollisions')?.textContent).toContain('docs/');
    expect(check('caseCollisions')?.querySelector('.check__badge--warning')).not.toBeNull();
    expect(check('largeFiles')?.textContent).toContain('50 MB, binary');
    expect(check('largeFiles')?.textContent).toContain('Git LFS');
    // Wat in orde is, krimpt tot een chip zolang er iets op te lossen is.
    expect(check('lineEndings')?.classList).toContain('check--chip');
  });

  it('zet core.longpaths met één klik aan en controleert opnieuw', async () => {
    backend.checkHealth.mockResolvedValueOnce(healthReport({ longPaths: LONG }));
    backend.checkHealth.mockResolvedValueOnce(healthReport({ longPaths: { ...LONG, enabled: true } }));

    await open();

    expect(check('longPaths')?.textContent).toContain('diep/pad.txt');
    expect(check('longPaths')?.textContent).toContain('270 characters');

    await click('Turn on long paths');

    expect(backend.enableLongPaths).toHaveBeenCalledWith(ROOT);
    await vi.waitFor(() => expect(backend.checkHealth).toHaveBeenCalledTimes(2));
    await settle();
    expect(text()).toContain('Turned on core.longpaths for this repository.');
    expect(button('Turn on long paths')).toBeUndefined();
    expect(check('longPaths')?.querySelector('.check__badge--info')).not.toBeNull();
  });

  it('biedt core.longpaths niet aan buiten Windows', async () => {
    backend.checkHealth.mockResolvedValue(healthReport({ windows: false, longPaths: LONG }));

    await open();

    expect(check('longPaths')?.textContent).toContain('would be too long for Windows');
    expect(button('Turn on long paths')).toBeUndefined();
  });

  it('laat het voorstel voor .gitattributes eerst zien en schrijft het daarna', async () => {
    const proposal = '# Line endings\n* text=auto\n\n*.png binary\n';
    const lines = { unruled: 4, gitattributes: '*.png binary\n', proposal };

    backend.checkHealth.mockResolvedValueOnce(healthReport({ lineEndings: lines }));
    backend.checkHealth.mockResolvedValueOnce(healthReport({ lineEndings: { gitattributes: proposal } }));

    await open();

    expect(dialog()?.querySelector('.check__proposal')).toBeNull();

    await click('Review .gitattributes…');

    expect(dialog()?.querySelector('.check__proposal')?.textContent).toBe(proposal);
    expect(check('lineEndings')?.textContent).toContain('does not commit it');
    expect(backend.writeGitattributes).not.toHaveBeenCalled();

    await click('Write .gitattributes');

    expect(backend.writeGitattributes).toHaveBeenCalledWith(ROOT, proposal, '*.png binary\n');
    await vi.waitFor(() => expect(text()).toContain('Wrote .gitattributes. Commit it in Changes.'));
    expect(dialog()?.querySelector('.check__proposal')).toBeNull();
    expect(button('Review .gitattributes…')).toBeUndefined();
  });

  it('schrijft niets bij Cancel', async () => {
    backend.checkHealth.mockResolvedValue(healthReport({ lineEndings: { unruled: 1, gitattributes: '', proposal: '* text=auto\n' } }));

    await open();
    await click('Review .gitattributes…');
    await click('Cancel');

    expect(dialog()?.querySelector('.check__proposal')).toBeNull();
    expect(backend.writeGitattributes).not.toHaveBeenCalled();
  });

  it('controleert opnieuw als .gitattributes intussen veranderde', async () => {
    const first = healthReport({ lineEndings: { unruled: 1, gitattributes: '', proposal: '* text=auto\n' } });
    const second = healthReport({ lineEndings: { unruled: 1, gitattributes: '*.png binary\n', proposal: '* text=auto\n\n*.png binary\n' } });

    backend.checkHealth.mockResolvedValueOnce(first).mockResolvedValueOnce(second);
    backend.writeGitattributes.mockRejectedValue(new AppError('health_stale', '.gitattributes'));

    await open();
    await click('Review .gitattributes…');
    await click('Write .gitattributes');

    await vi.waitFor(() => expect(backend.checkHealth).toHaveBeenCalledTimes(2));
    await settle();
    expect(text()).toContain('.gitattributes changed in the meantime');
    expect(text()).not.toContain('Wrote .gitattributes');

    // Het nieuwe voorstel ziet de gebruiker opnieuw voor hij schrijft.
    await click('Review .gitattributes…');

    expect(dialog()?.querySelector('.check__proposal')?.textContent).toBe('* text=auto\n\n*.png binary\n');
  });

  it('toont een fout van de controle en probeert het opnieuw met Check again', async () => {
    backend.checkHealth.mockRejectedValueOnce(new AppError('git_failed', 'fatal: kapot'));

    await open();

    expect(dialog()?.querySelector('[role="alert"]')?.textContent).toContain('fatal: kapot');

    await click('Check again');

    await vi.waitFor(() => expect(text()).toContain('checks out well on Windows'));
    expect(dialog()?.querySelector('[role="alert"]')).toBeNull();
  });

  /** Een knop in de bevestigingsdialoog, die los naast de gezondheidsdialoog staat. */
  async function clickConfirm(label: string): Promise<void> {

    await vi.waitFor(() => expect(document.querySelector('app-confirm-dialog')).not.toBeNull());

    const target = [...document.querySelectorAll<HTMLButtonElement>('app-confirm-dialog button')].find((b) => b.textContent?.trim() === label);

    expect(target, `knop ${label}`).toBeDefined();
    target?.click();
    await settle();
  }

  const CRLF = { crlf: [{ path: 'a.txt', mixed: false }], crlfCount: 1 };

  it('vraagt bevestiging voor Renormalize files en normaliseert daarna', async () => {
    backend.checkHealth.mockResolvedValueOnce(healthReport({ lineEndings: CRLF }));
    backend.checkHealth.mockResolvedValueOnce(healthReport());
    backend.renormalize.mockResolvedValue(3);

    await open();
    await click('Renormalize files…');

    // Eerst uitleg; er gebeurt nog niets.
    expect(document.querySelector('app-confirm-dialog')?.textContent).toContain('git add --renormalize .');
    expect(document.querySelector('app-confirm-dialog')?.textContent).toContain('Nothing is committed');
    expect(backend.renormalize).not.toHaveBeenCalled();

    await clickConfirm('Renormalize');

    expect(backend.renormalize).toHaveBeenCalledWith(ROOT);
    await vi.waitFor(() => expect(text()).toContain('Renormalized 3 files in the index. Review and commit them in Changes.'));
    expect(button('Renormalize files…')).toBeUndefined();
  });

  it('normaliseert niets als de bevestiging geannuleerd wordt', async () => {
    backend.checkHealth.mockResolvedValue(healthReport({ lineEndings: CRLF }));

    await open();
    await click('Renormalize files…');
    await clickConfirm('Cancel');

    expect(backend.renormalize).not.toHaveBeenCalled();
    expect(button('Renormalize files…')).toBeDefined();
  });

  it('biedt Renormalize files niet aan zolang bestanden zonder regel zijn of er geen CRLF is', async () => {
    backend.checkHealth.mockResolvedValueOnce(healthReport({ lineEndings: { ...CRLF, unruled: 2, proposal: '* text=auto\n' } }));

    await open();

    expect(button('Renormalize files…')).toBeUndefined();

    await click('Check again');
    await vi.waitFor(() => expect(backend.checkHealth).toHaveBeenCalledTimes(2));
    await settle();

    expect(button('Renormalize files…')).toBeUndefined();
  });

  it('toont een fout van het normaliseren, zoals een conflict', async () => {
    backend.checkHealth.mockResolvedValue(healthReport({ lineEndings: CRLF }));
    backend.renormalize.mockRejectedValue(new AppError('conflict', ''));

    await open();
    await click('Renormalize files…');
    await clickConfirm('Renormalize');

    await vi.waitFor(() => expect(dialog()?.querySelector('[role="alert"]')?.textContent).toContain('conflicts'));
  });

  it('toont namen die alleen in Unicode-normalisatie verschillen', async () => {
    backend.checkHealth.mockResolvedValue(
      healthReport({ normalization: { groups: [{ paths: ['caf\u00e9', 'cafe\u0301'], forms: ['composed', 'decomposed'] }], count: 1 } }),
    );

    await open();

    expect(check('normalization')?.querySelector('.check__badge--warning')).not.toBeNull();
    expect(check('normalization')?.textContent).toContain('cafe\u0301');
  });
});
