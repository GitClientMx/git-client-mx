import { ComponentFixture, TestBed } from '@angular/core/testing';

import { AppError } from '../../core/wails/app-error';
import { AdversaryResult, AdversaryState, AgentState } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { AdversarySection } from './adversary';
import { checkText, runText, untouchedText, verdictLabel } from './adversary-text';

const PATH = `${REPOSITORY.root}\\.claude\\worktrees\\one`;

function result(overrides: Partial<AdversaryResult> = {}): AdversaryResult {

  return {
    verdict: 'found',
    note: 'The new tests fail on the branch and pass on the base.',
    report: 'Empty input breaks it.',
    files: [{ path: 'lib_test.go', content: 'package x\n', truncated: false }],
    modified: [],
    ignored: [],
    check: {
      command: 'go test -count=1 .',
      branch: { passed: false, buildFailed: false, timedOut: false, exitCode: 1, output: 'FAIL' },
      base: { passed: true, buildFailed: false, timedOut: false, exitCode: 0, output: 'ok' },
    },
    finished: new Date(0),
    ...overrides,
  };
}

function state(phase: string, overrides: Partial<AdversaryState> = {}): AdversaryState {

  return { phase, started: new Date(0), status: null, result: null, restored: false, head: 'a'.repeat(40), current: true, proposal: '', ...overrides };
}

describe('AdversarySection', () => {
  let backend: FakeBackend;
  let fixture: ComponentFixture<AdversarySection>;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  async function show(current: AdversaryState): Promise<HTMLElement> {

    backend.adversaryState.mockResolvedValue(current);
    fixture = TestBed.createComponent(AdversarySection);
    fixture.componentRef.setInput('root', REPOSITORY.root);
    fixture.componentRef.setInput('path', PATH);
    await vi.waitFor(() => expect(backend.adversaryState).toHaveBeenCalled());
    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  function button(host: HTMLElement, label: string): HTMLButtonElement | undefined {

    return Array.from(host.querySelectorAll('button')).find((b) => b.textContent?.includes(label));
  }

  it('offers the button when there is no round yet, and starts the adversary', async () => {
    backend.startAdversary.mockRejectedValue(new Error('stop here'));
    const host = await show(state('idle'));

    expect(host.textContent).toContain('Starts a second Claude Code agent');
    button(host, 'Start')?.click();

    await vi.waitFor(() => expect(backend.startAdversary).toHaveBeenCalledWith(REPOSITORY.root, PATH));
  });

  it('shows the report of a working adversary and can check or stop it', async () => {
    backend.finishAdversary.mockResolvedValue(state('finished', { result: result() }));
    const host = await show(state('running', { status: { state: AgentState.AgentWorking, message: 'Trying empty input', options: [], plan: [], step: 0, checks: [], at: new Date(0) } }));

    expect(host.textContent).toContain('Reports: Trying empty input');
    expect(button(host, 'Start')).toBeUndefined();

    button(host, 'Check now')?.click();
    await vi.waitFor(() => expect(backend.finishAdversary).toHaveBeenCalledWith(REPOSITORY.root, PATH));

    button(host, 'Stop and discard')?.click();
    await vi.waitFor(() => expect(backend.discardAdversary).toHaveBeenCalledWith(REPOSITORY.root, PATH));
  });

  it('shows what was found, with the added test and the check on both sides', async () => {
    const host = await show(state('finished', { result: result() }));

    expect(host.querySelector('.adversary__verdict')?.textContent).toContain('Found a test that breaks this branch');
    expect(host.textContent).toContain('On the branch the new tests fail (exit code 1); on the base they pass.');
    expect(host.textContent).toContain('The adversary says: Empty input breaks it.');
    expect(host.querySelector('details summary')?.textContent).toBe('lib_test.go');
    expect(host.querySelector('.adversary__code')?.textContent).toBe('package x\n');
    expect(host.textContent).toContain('Save the test as a branch');
    expect(button(host, 'Try again')).toBeDefined();
  });

  it('zegt dat een uitkomst uit een eerdere sessie komt en over een eerdere stand van de branch gaat', async () => {
    const host = await show(state('finished', { result: result(), restored: true, current: false }));

    expect(host.textContent).toContain('kept from an earlier session');
    expect(host.textContent).toContain('about an earlier state of it');
    expect(host.textContent).toContain('does not hold up a merge');
  });

  it('zegt niets over een eerdere stand als de uitkomst nog klopt', async () => {
    const host = await show(state('finished', { result: result(), restored: false, current: true }));

    expect(host.textContent).not.toContain('earlier session');
    expect(host.textContent).not.toContain('earlier state');
  });

  it('bewaart een gevonden test op een voorstel-branch, en toont de branch daarna', async () => {
    backend.proposeAdversaryTest.mockResolvedValue({ branch: 'adversary/one', commit: 'c'.repeat(40) });
    const host = await show(state('finished', { result: result() }));

    expect(host.textContent).toContain('The agent\'s branch is not touched and nothing is merged');
    backend.adversaryState.mockResolvedValue(state('finished', { result: result(), proposal: 'adversary/one' }));
    button(host, 'Save the test as a branch')?.click();

    await vi.waitFor(() => expect(backend.proposeAdversaryTest).toHaveBeenCalledWith(REPOSITORY.root, PATH));
    await vi.waitFor(() => {
      fixture.detectChanges();

      expect(host.textContent).toContain('The test is saved on the branch adversary/one');
    });
    expect(button(host, 'Save the test as a branch')).toBeUndefined();
  });

  it('toont de voorstel-branch die uit een eerdere sessie komt, zonder knop', async () => {
    const host = await show(state('finished', { result: result(), proposal: 'adversary/one', restored: true }));

    expect(host.textContent).toContain('adversary/one');
    expect(button(host, 'Save the test as a branch')).toBeUndefined();
  });

  it('biedt geen voorstel-branch aan als er niets gevonden is', async () => {
    const host = await show(state('finished', { result: result({ verdict: 'nothing_found', files: [] }) }));

    expect(button(host, 'Save the test as a branch')).toBeUndefined();
    expect(host.textContent).toContain('Nothing was committed');
  });

  it('meldt een fout van het voorstel zonder de uitkomst kwijt te raken', async () => {
    backend.proposeAdversaryTest.mockRejectedValue(new AppError('invalid_argument', 'only a test that was shown to fail can be proposed'));
    const host = await show(state('finished', { result: result() }));

    button(host, 'Save the test as a branch')?.click();

    await vi.waitFor(() => {
      fixture.detectChanges();

      expect(host.textContent).toContain('Could not run the adversary');
    });
    expect(host.textContent).toContain('Empty input breaks it.');
  });
});

describe('adversary text', () => {
  it('names the verdicts', () => {
    expect(verdictLabel('found')).toBe('Found a test that breaks this branch');
    expect(verdictLabel('nothing_found')).toBe('Nothing found');
    expect(verdictLabel('unverified')).toBe('Unverified');
  });

  it('describes each side of the check', () => {
    const run = { passed: false, buildFailed: false, timedOut: false, exitCode: 2, output: '' };

    expect(runText({ ...run, passed: true })).toBe('pass');
    expect(runText({ ...run, timedOut: true })).toBe('time out');
    expect(runText({ ...run, buildFailed: true })).toBe('do not compile');
    expect(runText(run)).toBe('fail (exit code 2)');
    expect(checkText({ command: 'x', branch: run, base: null })).toBe('On the branch the new tests fail (exit code 2); they were not run on the base.');
  });

  it('lists what else the adversary touched', () => {
    expect(untouchedText(result())).toBe('');
    expect(untouchedText(result({ modified: ['a_test.go'], ignored: ['lib.go'] }))).toBe(
      'Changed existing test files, which are not checked: a_test.go. Also touched 1 other file, which is ignored: lib.go.',
    );
  });
});
