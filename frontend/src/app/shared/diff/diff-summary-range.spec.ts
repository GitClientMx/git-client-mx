import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { SubmoduleRange } from '../../core/wails/backend';
import { createFakeBackend, entry, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { hash, submoduleDiff } from '../../testing/fake-submodules';
import { DiffSummary } from './diff-summary';

const OLD = hash('a1b2c3d');
const NEW = hash('9f8e7d6');

@Component({
  imports: [DiffSummary],
  template: `<app-diff-summary [diff]="diff" />`,
})
class Host {

  diff = submoduleDiff(OLD, NEW);
}

function range(overrides: Partial<SubmoduleRange> = {}): SubmoduleRange {

  return { missing: false, added: [], addedMore: false, removed: [], removedMore: false, ...overrides };
}

/** De commits tussen de oude en nieuwe commit van een gewijzigde submodule, onder de diff. */
describe('DiffSummary met de commits van een submodule', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(Host);

    fixture.autoDetectChanges();
    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  it('toont wat erbij kwam, met de hash, het onderwerp en de auteur', async () => {
    backend.submoduleRange.mockResolvedValue(range({ added: [entry(hash('c0ffee1'), { subject: 'Fix the parser' })], addedMore: true }));

    const root = await render();

    await vi.waitFor(() => expect(root.textContent).toContain('New in the submodule: 1+ commits'));
    expect(root.textContent).toContain('c0ffee1');
    expect(root.textContent).toContain('Fix the parser');
    expect(root.textContent).toContain('Ann');
    expect(root.textContent).not.toContain('No longer included');
    expect(backend.submoduleRange).toHaveBeenCalledWith(REPOSITORY.root, 'sub/lib', OLD, NEW);
  });

  it('toont bij een stap terug wat eraf ging', async () => {
    backend.submoduleRange.mockResolvedValue(range({ removed: [entry(hash('baddeed'), { subject: 'Revert me' })] }));

    const root = await render();

    await vi.waitFor(() => expect(root.textContent).toContain('No longer included: 1 commit'));
    expect(root.textContent).not.toContain('New in the submodule');
  });

  it('legt uit dat de commits ontbreken als de submodule ze niet kent', async () => {
    backend.submoduleRange.mockResolvedValue(range({ missing: true }));

    const root = await render();

    await vi.waitFor(() => expect(root.textContent).toContain('not available here'));
  });
});
