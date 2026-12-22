import { TestBed } from '@angular/core/testing';

import { QueueCoverage, QueueItem, SmellKind } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, provideFakeBackend, queueItem, REPOSITORY } from '../../testing/fake-backend';
import { coverageState, CoverageCheckSection, lineRanges } from './coverage-check';
import { smellHeading, smellHint } from './merge-queue-text';

function coverage(patch: Partial<QueueCoverage> = {}): QueueCoverage {

  return {
    whole: false,
    commit: 'b'.repeat(40),
    reports: ['coverage.out'],
    problems: [],
    measured: 5,
    uncovered: 3,
    files: [{ path: 'pkg/a.go', lines: [3, 4, 9] }],
    unmeasured: [],
    ...patch,
  };
}

describe('coverageState', () => {
  const item = (value: QueueCoverage | null): QueueItem => queueItem('one', { coverage: value });

  it('shortens line numbers', () => {
    expect(lineRanges([3, 4, 5, 9, 11, 12])).toBe('3-5, 9, 11-12');
  });

  it('says clearly when there is no report for what was tested', () => {
    expect(coverageState([], item(null)).result).toContain('not set up');
    expect(coverageState(['coverage.out'], item(null)).result).toContain('no coverage report');
    expect(coverageState(['coverage.out'], item(coverage({ reports: [] }))).result).toBe('no coverage report');
    expect(coverageState(['coverage.out'], item(coverage({ commit: 'c'.repeat(40) }))).result).toContain('earlier one');
  });

  it('counts the lines without a test', () => {
    expect(coverageState(['coverage.out'], item(coverage())).result).toBe('no test runs 3 of 5 changed lines');
    expect(coverageState(['coverage.out'], item(coverage({ uncovered: 0, files: [] }))).tone).toBe('ok');
  });
});

describe('CoverageCheckSection', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  it('asks the agent for tests', async () => {
    const fixture = TestBed.createComponent(CoverageCheckSection);

    fixture.componentRef.setInput('root', REPOSITORY.root);
    fixture.componentRef.setInput('path', '/w/one');
    fixture.componentRef.setInput('item', queueItem('one', { coverage: coverage() }));
    await fixture.whenStable();

    const element = fixture.nativeElement as HTMLElement;

    expect(element.textContent).toContain('pkg/a.go');
    expect(element.textContent).toContain('3-4, 9');
    Array.from(element.querySelectorAll('button')).find((button) => button.textContent?.trim() === 'Ask the agent for tests')?.click();
    await vi.waitFor(() => expect(backend.sendCoverage).toHaveBeenCalledWith(REPOSITORY.root, '/w/one'));
  });
});

describe('smell texts', () => {
  const smell = (kind: SmellKind): QueueItem['smells'][number] => ({ kind, pattern: '', file: 'a', line: 1, text: '' });

  it('explains packages as packages, not as silenced tests', () => {
    const packages = [smell(SmellKind.SmellDependency)];

    expect(smellHeading(packages)).toBe('New packages?');
    expect(smellHint(packages)).not.toContain('skipping');
    expect(smellHint(packages)).toContain('Packages the branch adds');
  });

  it('treats lookalike and indirect packages as packages', () => {
    const packages = [smell(SmellKind.SmellLookalike), smell(SmellKind.SmellIndirectDependency)];

    expect(smellHeading(packages)).toBe('New packages?');
    expect(smellHint(packages)).not.toContain('skipping');
  });

  it('keeps both explanations for a mix', () => {
    const mix = [smell(SmellKind.SmellDependency), smell(SmellKind.SmellSkippedTest)];

    expect(smellHeading(mix)).toBe('Lowered the bar?');
    expect(smellHint(mix)).toContain('skipping');
    expect(smellHint(mix)).toContain('Packages the branch adds');
  });
});
