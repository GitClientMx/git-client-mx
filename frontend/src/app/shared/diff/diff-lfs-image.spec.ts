import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { FileDiff, ImagePair } from '../../core/wails/backend';
import { lfsDiff } from '../../testing/fake-submodules';
import { DiffPanel } from './diff-panel';

@Component({
  imports: [DiffPanel],
  template: `<app-diff-panel path="logo.png" storageKey="diff-lfs-image-spec" [diff]="diff()" [images]="images()" />`,
})
class Host {

  readonly diff = signal<FileDiff | null>(null);
  readonly images = signal<ImagePair | null>(null);
}

/** Een afbeelding in Git LFS: de afbeelding zelf, niet het LFS-object met zijn pointer. */
describe('DiffPanel met een afbeelding in Git LFS', () => {
  beforeEach(() => {
    // jsdom rekent geen layout uit; zonder hoogte tekent virtual scroll geen enkele rij.
    vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(600);
  });

  afterEach(() => vi.restoreAllMocks());

  async function render(images: ImagePair | null): Promise<HTMLElement> {

    const fixture = TestBed.createComponent(Host);

    fixture.componentInstance.diff.set(lfsDiff(0, 2048));
    fixture.componentInstance.images.set(images);
    fixture.autoDetectChanges();
    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  it('toont de afbeelding als het object gedownload is', async () => {
    const root = await render({ before: '', after: 'data:image/png;base64,AA==', tooLarge: false, lfsMissing: false });

    await vi.waitFor(() => expect(root.querySelector('app-image-diff img')?.getAttribute('src')).toBe('data:image/png;base64,AA=='));
    expect(root.querySelector('app-diff-summary')).toBeNull();
  });

  it('zegt dat het object niet gedownload is, en waar dat te doen is', async () => {
    const root = await render({ before: '', after: '', tooLarge: false, lfsMissing: true });

    await vi.waitFor(() => expect(root.querySelector('app-image-diff')?.textContent).toContain('has not been downloaded'));
    expect(root.querySelector('app-image-diff')?.textContent).toContain('Pull LFS files');
  });

  it('toont zonder afbeeldingen het LFS-object zoals altijd', async () => {
    const root = await render(null);

    await vi.waitFor(() => expect(root.querySelector('app-diff-summary')).not.toBeNull());
    expect(root.querySelector('app-image-diff')).toBeNull();
  });
});
