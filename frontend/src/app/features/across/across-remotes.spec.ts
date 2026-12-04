import { ApplicationRef } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { AcrossRow } from '../../core/state/across-store';
import { AppError } from '../../core/wails/app-error';
import { Remote } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, MOVED, provideFakeBackend } from '../../testing/fake-backend';
import { AcrossRemotes } from './across-remotes';

const REMOTES: Record<string, Remote[]> = {
  'C:\\r\\app': [
    { name: 'github', url: 'https://github.com/me/app.git', pushUrl: '', default: false },
    { name: 'origin', url: 'https://codeberg.org/me/app.git', pushUrl: '', default: false },
  ],
  'C:\\r\\tool': [{ name: 'origin', url: 'git@github.com:me/tool.git', pushUrl: '', default: false }],
};

function row(path: string, name: string): AcrossRow {

  return { path, name, loading: false, repository: null, error: null };
}

describe('AcrossRemotes', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    backend.acrossRemotes.mockImplementation((_group, path) => Promise.resolve(REMOTES[path] ?? []));
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  async function render(): Promise<HTMLElement> {

    const fixture = TestBed.createComponent(AcrossRemotes);
    const root = fixture.nativeElement as HTMLElement;

    fixture.componentRef.setInput('group', 'work');
    fixture.componentRef.setInput('repositoriesOf', [row('C:\\r\\app', 'app'), row('C:\\r\\tool', 'tool')]);
    fixture.autoDetectChanges();
    await vi.waitFor(() => expect(root.querySelectorAll('.grid__row')).toHaveLength(3));

    return root;
  }

  function button(scope: ParentNode, label: string): HTMLButtonElement {

    const found = [...scope.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim().startsWith(label));

    if (found === undefined) {
      throw new Error(`no button ${label}`);
    }

    return found;
  }

  function select(root: HTMLElement, ...indexes: number[]): void {

    const boxes = [...root.querySelectorAll<HTMLInputElement>('.grid__row input[type=checkbox]')];

    indexes.forEach((index) => boxes[index].click());
  }

  async function stable(): Promise<void> {

    await TestBed.inject(ApplicationRef).whenStable();
  }

  it('zet de remotes van alle repositories in één tabel, te filteren op host', async () => {
    const root = await render();

    expect(backend.acrossRemotes).toHaveBeenCalledWith('work', 'C:\\r\\app');
    expect(root.querySelector('.bar__summary')?.textContent).toContain('2 repositories · 3 remotes · 2 on GitHub and 1 on Codeberg');

    button(root, 'codeberg.org').click();
    await stable();

    expect([...root.querySelectorAll('.grid__row')].map((r) => r.textContent)).toEqual([expect.stringContaining('codeberg.org/me/app')]);
  });

  it('zet de gekozen remotes op SSH na een voorbeeld van elk nieuw adres', async () => {
    const root = await render();

    select(root, 0, 2);
    await stable();
    expect(root.querySelector('.actions b')?.textContent).toBe('2 selected');
    button(root, 'Switch to SSH').click();

    const dialog = await vi.waitFor(() => {
      const found = document.querySelector('.change__list') as HTMLElement;

      expect(found.textContent).toContain('→ git@github.com:me/app.git');

      return found;
    });

    expect(dialog.textContent).toContain('stays: already SSH');
    button(document.querySelector('.cdk-dialog-container') as HTMLElement, 'Change 1 address').click();

    await vi.waitFor(() => expect(backend.acrossSetRemoteUrl).toHaveBeenCalledWith('work', 'C:\\r\\app', 'github', 'git@github.com:me/app.git'));
    expect(backend.acrossSetRemoteUrl).toHaveBeenCalledTimes(1);
  });

  it('verhuist de gekozen remotes naar een andere host en zegt per remote hoe het ging', async () => {
    backend.publishHosts.mockResolvedValue([{ host: 'codeberg.org', kind: 'forgejo', supported: true, ownerName: 'organization', note: '' }]);
    backend.publishOwners.mockResolvedValue([{ path: 'me', group: false }]);
    backend.acrossMoveRemote.mockImplementation((_group, path) =>
      Promise.resolve(path === 'C:\\r\\tool'
        ? { ...MOVED, address: 'git@codeberg.org:me/tool.git', switched: false, rejected: ['main'], problem: '1 on codeberg.org differ from here (main)' }
        : MOVED),
    );
    const root = await render();

    select(root, 0, 2);
    await stable();
    button(root, 'Move to another host').click();

    const sheet = await vi.waitFor(() => {
      const found = document.querySelector('.cdk-dialog-container') as HTMLElement;

      expect(found.textContent).toContain('→ git@codeberg.org:me/tool.git');

      return found;
    });

    expect(sheet.textContent).toContain('Move 2 remotes to Codeberg');
    expect(sheet.textContent).toContain('create · push · switch');
    button(sheet, 'Move 2 remotes').click();

    await vi.waitFor(() => expect(sheet.textContent).toContain('Moved 1 of 2'));
    expect(backend.acrossMoveRemote).toHaveBeenCalledWith('work', 'C:\\r\\app', {
      host: 'codeberg.org', owner: 'me', private: true, create: true, push: true, remote: 'github', keep: 'github-old',
    });
    expect(sheet.textContent).toContain('✓ created · 2 branches, 1 tag · switched');
    expect(sheet.textContent).toContain('! 1 on codeberg.org differ from here (main)');
  });

  it('maakt per repository één remote de standaard', async () => {
    const root = await render();

    select(root, 0, 1);
    await stable();
    expect(button(root, 'Make default').disabled).toBe(true);

    select(root, 1, 2);
    await stable();
    button(root, 'Make default').click();

    await vi.waitFor(() => expect(backend.acrossSetDefaultRemote).toHaveBeenCalledWith('work', 'C:\\r\\tool', 'origin'));
    expect(backend.acrossSetDefaultRemote).toHaveBeenCalledWith('work', 'C:\\r\\app', 'github');
  });

  it('haalt de gekozen remotes op en zegt per regel hoe het ging', async () => {
    backend.acrossFetchRemote.mockImplementation((_group, path) => (path === 'C:\\r\\tool' ? Promise.reject(new AppError('auth_failed', 'no key')) : Promise.resolve()));
    const root = await render();

    select(root, 0, 2);
    await stable();
    button(root, 'Fetch').click();

    await vi.waitFor(() => expect(root.querySelector('.grid__state--bad')?.textContent).toBe('Failed: no key'));
    expect(root.querySelector('.grid__state--ok')?.textContent).toBe('Fetched');
  });
});
