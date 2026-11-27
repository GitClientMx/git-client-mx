import { TestBed } from '@angular/core/testing';

import { DiffToolPreference } from '../../core/state/diff-tool-preference';
import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { DiffToolActions, diffSide } from './diff-tool-actions';

describe('DiffToolActions', () => {
  let backend: FakeBackend;

  const sides = { old: diffSide('abc', 'a.txt'), new: diffSide('', 'a.txt') };

  beforeEach(async () => {
    localStorage.clear();
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  it('offers nothing without a selected file', () => {
    expect(TestBed.inject(DiffToolActions).action(null)).toEqual([]);
  });

  it('opens both sides in the chosen diff tool', async () => {
    TestBed.inject(DiffToolPreference).tool.set('meld');
    const [action] = TestBed.inject(DiffToolActions).action(sides);

    expect(action.label).toBe('Open in diff tool');
    action.run();

    await vi.waitFor(() => expect(backend.openDiffTool).toHaveBeenCalledWith(REPOSITORY.root, 'meld {local} {remote}', sides.old, sides.new));
  });

  it('asks for a tool in Settings when none is chosen', async () => {
    TestBed.inject(DiffToolActions).action(sides)[0].run();

    await vi.waitFor(() => expect(document.querySelector('.confirm')?.textContent).toContain('Choose a diff tool under Settings first.'));
    expect(backend.openDiffTool).not.toHaveBeenCalled();
  });

  it('tells the user when the tool was not found', async () => {
    TestBed.inject(DiffToolPreference).tool.set('meld');
    backend.openDiffTool.mockRejectedValue(new AppError('tool_not_found', 'meld'));
    TestBed.inject(DiffToolActions).action(sides)[0].run();

    await vi.waitFor(() => expect(document.querySelector('.confirm')?.textContent).toContain('The diff or merge tool was not found'));
  });
});
