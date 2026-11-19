import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { FileDiff } from '../../core/wails/backend';
import { hash, lfsDiff, submoduleDiff } from '../../testing/fake-submodules';
import { DiffPanel } from './diff-panel';

/** Lazy geladen inhoud (@defer) kan onder belasting langer dan de standaard seconde duren. */
const DEFERRED = { timeout: 5000 };

@Component({
  imports: [DiffPanel],
  template: `<app-diff-panel path="x" storageKey="diff-summary-spec" [diff]="diff()" />`,
})
class Host {

  readonly diff = signal<FileDiff | null>(null);
}

describe('DiffPanel met een submodule of een LFS-object', () => {
  beforeEach(() => {
    // jsdom rekent geen layout uit; zonder hoogte tekent virtual scroll geen enkele rij.
    vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(600);
  });

  afterEach(() => vi.restoreAllMocks());

  async function render(diff: FileDiff): Promise<{ root: HTMLElement; host: Host }> {

    const fixture = TestBed.createComponent(Host);

    fixture.componentInstance.diff.set(diff);
    fixture.autoDetectChanges();
    await fixture.whenStable();

    return { root: fixture.nativeElement as HTMLElement, host: fixture.componentInstance };
  }

  async function summary(root: HTMLElement, label: string): Promise<HTMLElement> {

    let found: HTMLElement | null = null;

    await vi.waitFor(() => {
      found = root.querySelector<HTMLElement>(`[role="group"][aria-label="${label}"]`);
      expect(found).not.toBeNull();
    }, DEFERRED);

    return found as unknown as HTMLElement;
  }

  it('toont een LFS-pointer als LFS-object met de grootte ervoor en erna', async () => {
    const { root } = await render(lfsDiff(1024, 2.5 * 1024 * 1024));
    const lfs = await summary(root, 'LFS object');

    expect(lfs.textContent).toContain('A file stored in Git LFS changed');
    expect(lfs.textContent).toContain('1 KB');
    expect(lfs.textContent).toContain('2.5 MB');
    expect(lfs.textContent).toContain('aaaaaaa');
    expect(lfs.textContent).toContain('bbbbbbb');
    expect(lfs.textContent).not.toContain('version https://git-lfs.github.com/spec/v1');
    expect(root.querySelector('[data-line]')).toBeNull();
  });

  it('toont op verzoek toch de tekst van de pointer', async () => {
    const { root } = await render(lfsDiff(1024, 2048));
    const lfs = await summary(root, 'LFS object');

    [...lfs.querySelectorAll('button')].find((b) => b.textContent?.includes('Show pointer text'))?.click();

    await vi.waitFor(() => expect(root.querySelectorAll('[data-line]').length).toBeGreaterThan(0), DEFERRED);
    expect(root.textContent).toContain('version https://git-lfs.github.com/spec/v1');
  });

  it('toont een nieuw LFS-object zonder kant ervoor', async () => {
    const diff = lfsDiff(0, 4096);
    const { root } = await render({ ...diff, lfs: { old: null, new: diff.lfs?.new ?? null } });
    const lfs = await summary(root, 'LFS object');

    expect(lfs.textContent).toContain('A new file stored in Git LFS');
    expect(lfs.textContent).not.toContain('Before');
    expect(lfs.textContent).toContain('4 KB');
  });

  it('toont een submodule met de commit ervoor en erna', async () => {
    const { root } = await render(submoduleDiff(hash('a1b2c3d'), hash('9f8e7d6'), true));
    const sub = await summary(root, 'Submodule');

    expect(sub.textContent).toContain('Now at a different commit.');
    expect(sub.textContent).toContain('a1b2c3d');
    expect(sub.textContent).toContain('9f8e7d6');
    expect(sub.textContent).toContain('changes of its own');
    expect(root.textContent).not.toContain('No content changes');
  });

  it('noemt een nieuwe submodule en een die alleen eigen wijzigingen heeft', async () => {
    const { root, host } = await render(submoduleDiff('', hash('a1b2c3d')));

    expect((await summary(root, 'Submodule')).textContent).toContain('Added, at commit a1b2c3d.');

    host.diff.set(submoduleDiff(hash('a1b2c3d'), hash('a1b2c3d'), true));
    await vi.waitFor(() => expect(root.textContent).toContain('Still at the recorded commit a1b2c3d.'), DEFERRED);
  });
});
