import { Clipboard } from '@angular/cdk/clipboard';
import { Dialog } from '@angular/cdk/dialog';
import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { showDiagnostics } from './diagnostics-dialog';

describe('DiagnosticsDialog', () => {
  let backend: FakeBackend;

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  beforeEach(() => {
    backend = createFakeBackend();
    backend.diagnostics.mockResolvedValue('Git Client MX diagnostics\n\n== App ==\nVersion: 1.2.3\n');
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  function dialog(): HTMLElement {

    return document.querySelector('.diagnostics') as HTMLElement;
  }

  it('toont de tekst voor de repository in de tab, om te lezen', async () => {
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    void showDiagnostics(TestBed.inject(Dialog));

    await vi.waitFor(() => expect(dialog()?.querySelector('textarea')).not.toBeNull());

    const text = dialog().querySelector('textarea') as HTMLTextAreaElement;

    expect(backend.diagnostics).toHaveBeenCalledWith(REPOSITORY.root);
    expect(text.readOnly).toBe(true);
    expect(text.value).toContain('Version: 1.2.3');
    expect(dialog().textContent).toContain('sends nothing by itself');
  });

  it('vraagt zonder open repository om alleen het algemene deel', async () => {
    void showDiagnostics(TestBed.inject(Dialog));

    await vi.waitFor(() => expect(backend.diagnostics).toHaveBeenCalledWith(''));
  });

  it('kopieert de tekst en zegt dat het gelukt is', async () => {
    const copy = vi.spyOn(TestBed.inject(Clipboard), 'copy').mockReturnValue(true);

    void showDiagnostics(TestBed.inject(Dialog));
    await vi.waitFor(() => expect(dialog()?.querySelector('textarea')).not.toBeNull());

    const button = Array.from(dialog().querySelectorAll<HTMLButtonElement>('button')).find((b) => b.textContent?.includes('Copy')) as HTMLButtonElement;

    button.click();

    expect(copy).toHaveBeenCalledWith('Git Client MX diagnostics\n\n== App ==\nVersion: 1.2.3\n');
    await vi.waitFor(() => expect(button.textContent).toContain('Copied'));
  });

  it('zegt in gewone woorden dat het niet lukte, en laat niets kopiëren', async () => {
    backend.diagnostics.mockRejectedValue(new AppError('not_open', ''));
    void showDiagnostics(TestBed.inject(Dialog));

    await vi.waitFor(() => expect(dialog()?.querySelector('.dialog__error')).not.toBeNull());

    const button = Array.from(dialog().querySelectorAll<HTMLButtonElement>('button')).find((b) => b.textContent?.includes('Copy')) as HTMLButtonElement;

    expect(button.disabled).toBe(true);
    expect(dialog().querySelector('textarea')).toBeNull();
  });
});
