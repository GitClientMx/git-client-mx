import { Clipboard } from '@angular/cdk/clipboard';
import { ApplicationRef } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { SecretFinding } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { BranchSecrets } from './branch-secrets';
import { removeFileCommand, REPLACE_TEXT_COMMAND, secretPlace, shellQuote } from './branch-secrets-text';

const PATH = `${REPOSITORY.root}\\.claude\\worktrees\\one`;

function finding(overrides: Partial<SecretFinding> = {}): SecretFinding {

  return { path: 'src/conf.go', line: 3, kind: 'GitHub token', masked: 'ghp_••••', low: false, key: 'k1', searchable: true, commit: '', ...overrides };
}

describe('branch-secrets-text', () => {
  it('names the place with the line when there is one', () => {
    expect(secretPlace(finding())).toBe('src/conf.go:3');
    expect(secretPlace(finding({ commit: '0123456789abcdef' }))).toBe('src/conf.go:3 in commit 01234567, removed later');
    expect(secretPlace(finding({ line: 0, path: '.env' }))).toBe('.env');
  });

  it('quotes a path for a shell', () => {
    expect(shellQuote('a b.txt')).toBe('\'a b.txt\'');
    expect(shellQuote('it\'s')).toBe('\'it\'\\\'\'s\'');
    expect(removeFileCommand('src/conf.go')).toBe('git filter-repo --invert-paths --path \'src/conf.go\'');
  });
});

describe('BranchSecrets', () => {
  let backend: FakeBackend;
  const copied: string[] = [];

  beforeEach(() => {
    copied.length = 0;
    backend = createFakeBackend();
    TestBed.configureTestingModule({
      providers: [provideFakeBackend(backend), { provide: Clipboard, useValue: { copy: (text: string) => copied.push(text) } }],
    });
  });

  async function open(): Promise<HTMLElement> {

    const fixture = TestBed.createComponent(BranchSecrets);

    fixture.componentRef.setInput('root', REPOSITORY.root);
    fixture.componentRef.setInput('path', PATH);
    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  async function click(host: HTMLElement, label: string): Promise<void> {

    const button = Array.from(host.querySelectorAll('button')).find((b) => b.textContent?.includes(label));

    button?.click();
    await TestBed.inject(ApplicationRef).whenStable();
  }

  it('scans only on request and shows masked findings', async () => {
    backend.scanBranchSecrets.mockResolvedValue({ findings: [finding()], dismissed: 0, partial: false });

    const host = await open();

    expect(backend.scanBranchSecrets).not.toHaveBeenCalled();

    await click(host, 'Scan');
    await vi.waitFor(() => expect(host.textContent).toContain('src/conf.go:3'));

    expect(backend.scanBranchSecrets).toHaveBeenCalledWith(REPOSITORY.root, PATH);
    expect(host.textContent).toContain('ghp_••••');
  });

  it('says so when nothing is found', async () => {
    const host = await open();

    await click(host, 'Scan');
    await vi.waitFor(() => expect(host.textContent).toContain('No recognisable secrets'));
  });

  it('shows the checklist with a command to copy when the value is in the history, and runs nothing', async () => {
    backend.scanBranchSecrets.mockResolvedValue({ findings: [finding()], dismissed: 0, partial: false });
    backend.findBranchSecretInHistory.mockResolvedValue({ commits: [{ hash: 'abcdef0123456789', subject: 'add token', date: new Date(0) }], truncated: false });

    const host = await open();

    await click(host, 'Scan');
    await vi.waitFor(() => expect(host.textContent).toContain('Search history'));
    await click(host, 'Search history');
    await vi.waitFor(() => expect(host.textContent).toContain('Rotate it.'));

    expect(host.textContent).toContain('Remove it from the history');
    expect(host.textContent).toContain('Warn the others');
    expect(host.textContent).toContain('not installed with git by default');
    expect(host.textContent).toContain(removeFileCommand('src/conf.go'));
    expect(host.textContent).toContain(REPLACE_TEXT_COMMAND);

    await click(host, 'Copy');

    expect(copied).toEqual([removeFileCommand('src/conf.go')]);
  });
});
