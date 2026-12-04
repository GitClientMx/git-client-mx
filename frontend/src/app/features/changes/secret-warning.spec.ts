import { TestBed } from '@angular/core/testing';

import { ChangesStore } from '../../core/state/changes-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { ChangeKind, IgnoreScope, SecretFinding } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, file, provideFakeBackend, REPOSITORY, status } from '../../testing/fake-backend';
import { SecretWarning } from './secret-warning';

function finding(overrides: Partial<SecretFinding> = {}): SecretFinding {

  return { path: 'config/app.go', line: 3, kind: 'GitHub token', masked: 'ghp_••••', low: false, key: 'k1', searchable: true, commit: '', ...overrides };
}

describe('SecretWarning', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    backend.status.mockResolvedValue(status([file('config/app.go', { staged: ChangeKind.ChangeAdded }), file('b.txt', { staged: ChangeKind.ChangeModified })]));
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    TestBed.tick();
    await TestBed.inject(ChangesStore).refresh();

    const fixture = TestBed.createComponent(SecretWarning);

    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  function button(root: HTMLElement, text: string): HTMLButtonElement | undefined {

    return [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === text);
  }

  it('zegt niets zolang er geen vondst is', async () => {
    const root = await render();

    expect(backend.scanSecrets).toHaveBeenCalledWith(REPOSITORY.root);
    expect(root.querySelector('.secrets')).toBeNull();
  });

  it('toont bestand, regel, soort en gemaskeerd begin, en zegt dat het eruit moet', async () => {
    backend.scanSecrets.mockResolvedValue({ findings: [finding()], dismissed: 0, partial: false });

    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('.secrets')).not.toBeNull());
    expect(root.textContent).toContain('config/app.go:3');
    expect(root.textContent).toContain('GitHub token');
    expect(root.textContent).toContain('ghp_••••');
    expect(root.textContent).toContain('Keep it out of the commit');
  });

  it('haalt het bestand uit de index', async () => {
    backend.scanSecrets.mockResolvedValue({ findings: [finding()], dismissed: 0, partial: false });

    const root = await render();

    await vi.waitFor(() => expect(button(root, 'Unstage file')).toBeDefined());
    button(root, 'Unstage file')?.click();
    await vi.waitFor(() => expect(backend.unstage).toHaveBeenCalledWith(REPOSITORY.root, ['config/app.go']));
  });

  it('voegt een nieuw bestand aan .gitignore toe en haalt het uit de index, maar biedt dat niet aan bij een gewijzigd bestand', async () => {
    backend.scanSecrets.mockResolvedValue({ findings: [finding(), finding({ path: 'b.txt', key: 'k2' })], dismissed: 0, partial: false });
    backend.ignoreFile.mockResolvedValue({ pattern: '/config/app.go', added: true, tracked: ['config/app.go'] });

    const root = await render();

    await vi.waitFor(() => expect(root.querySelectorAll('.secrets__item').length).toBe(2));
    expect(root.querySelectorAll('button[title^="Add the file to .gitignore"]').length).toBe(1);

    button(root, 'Add to .gitignore')?.click();
    await vi.waitFor(() => expect(backend.stopTracking).toHaveBeenCalledWith(REPOSITORY.root, ['config/app.go']));
    expect(backend.ignoreFile).toHaveBeenCalledWith(REPOSITORY.root, 'config/app.go', IgnoreScope.IgnoreFile);
  });

  it('zet een regel af en scant opnieuw', async () => {
    backend.scanSecrets.mockResolvedValueOnce({ findings: [finding()], dismissed: 0, partial: false }).mockResolvedValue({ findings: [], dismissed: 1, partial: false });

    const root = await render();

    await vi.waitFor(() => expect(button(root, 'Not a secret')).toBeDefined());
    button(root, 'Not a secret')?.click();

    await vi.waitFor(() => expect(backend.dismissSecrets).toHaveBeenCalledWith(REPOSITORY.root, ['k1']));
    await vi.waitFor(() => expect(root.querySelector('.secrets')).toBeNull());
    expect(root.textContent).toContain('1 secret warning is turned off');

    button(root, 'Turn them on again')?.click();
    await vi.waitFor(() => expect(backend.restoreDismissedSecrets).toHaveBeenCalledWith(REPOSITORY.root));
  });

  it('zoekt in de historie en zegt dat het geheim eerst geroteerd moet worden', async () => {
    backend.scanSecrets.mockResolvedValue({ findings: [finding()], dismissed: 0, partial: false });
    backend.findSecretInHistory.mockResolvedValue({ commits: [{ hash: 'abcdef0123456789', subject: 'Add config', date: new Date('2026-11-01T10:00:00Z') }], truncated: false });

    const root = await render();

    await vi.waitFor(() => expect(button(root, 'Search history')).toBeDefined());
    button(root, 'Search history')?.click();

    await vi.waitFor(() => expect(root.querySelector('.secrets__history')).not.toBeNull());
    expect(backend.findSecretInHistory).toHaveBeenCalledWith(REPOSITORY.root, 'k1');
    expect(root.querySelector('.secrets__history')?.textContent).toContain('Rotate it first');
    expect(root.querySelector('.secrets__history')?.textContent).toContain('abcdef01 Add config');
  });

  it('biedt geen zoekopdracht voor een .env-bestand als geheel', async () => {
    backend.scanSecrets.mockResolvedValue({ findings: [finding({ path: '.env', line: 0, kind: '.env file with values', masked: '', searchable: false })], dismissed: 0, partial: false });

    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('.secrets')).not.toBeNull());
    expect(button(root, 'Search history')).toBeUndefined();
    expect(root.textContent).toContain('.env');
  });

  it('laat een mislukte scan geen waarschuwing geven', async () => {
    backend.scanSecrets.mockRejectedValue(new Error('git faalde'));

    const root = await render();

    expect(root.querySelector('.secrets')).toBeNull();
  });
});
