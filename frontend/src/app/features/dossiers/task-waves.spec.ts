import { Dialog } from '@angular/cdk/dialog';
import { ComponentFixture, TestBed } from '@angular/core/testing';

import { StartDraftStore } from '../../core/state/start-draft-store';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { TaskPlanner } from './task-planner';
import { TaskWaves } from './task-waves';
import { agentTask, placingNotes, waveGroups } from './task-waves-text';

const SPEC = '# Spec: Dark mode\n\n## Acceptance criteria\n- A switch is in Settings';

describe('tasks from a spec', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  afterEach(() => TestBed.inject(Dialog).closeAll());

  function waves(): ComponentFixture<TaskWaves> {

    const fixture = TestBed.createComponent(TaskWaves);

    fixture.componentRef.setInput('root', REPOSITORY.root);
    fixture.detectChanges();

    return fixture;
  }

  it('zegt per taak waarom ze alleen of niet ingedeeld is, en zet geen onbruikbaar pad in de opdracht', () => {
    const placing = { files: [{ path: '../x', valid: false, kind: '', agents: [] }], wave: 0, unpredictable: true, unknown: [9], cycle: false, blocked: [2] };

    expect(placingNotes(placing)).toEqual([
      'Not every path can be used, so overlap cannot be predicted. It gets a wave of its own.',
      'It waits for task 9, which the proposal does not have.',
      'It waits for task 2, which is not in a wave.',
    ]);
    expect(agentTask({ title: 'a', task: 'Do it', files: ['../x'], after: [] }, placing)).toBe('Do it');
    expect(waveGroups({ waves: [], tasks: [placing] })).toEqual([{ title: 'Not in a wave', numbers: [1] }]);
  });

  it('bewaart het voorstel als de weergave verdwijnt en geeft de opdracht door', async () => {
    const first = waves();

    await TestBed.inject(TaskPlanner).propose(REPOSITORY.root, SPEC);
    expect(backend.sendTasks).toHaveBeenCalledWith(REPOSITORY.root, 'p5', []);
    first.destroy();

    const again = waves();
    const taken = vi.fn();

    again.componentInstance.take.subscribe(taken);
    await again.whenStable();

    const element = again.nativeElement as HTMLElement;

    expect(element.textContent).toContain('Wave 1');
    expect(element.textContent).toContain('not a guarantee');
    expect(element.textContent).toContain('file exists');
    element.querySelector<HTMLButtonElement>('[aria-label="Use task 1"]')?.click();
    expect(taken).toHaveBeenCalledWith({ number: 1, task: 'Add a switch.\n\nExpected files (a prediction, not a limit):\n- src/settings.ts' });
  });

  it('houdt de taken als het indelen mislukt', async () => {
    backend.planTasks.mockRejectedValue(new Error('no'));

    await TestBed.inject(TaskPlanner).propose(REPOSITORY.root, SPEC);

    expect(TestBed.inject(StartDraftStore).of(REPOSITORY.root).proposal()?.tasks.length).toBe(1);
    expect((waves().nativeElement as HTMLElement).textContent).toContain('not grouped yet');
  });
});
