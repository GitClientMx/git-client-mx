import { RelatedTest } from '../../core/wails/backend';
import { reasonText, reasonsText, relatedSummary } from './related-tests-text';

describe('related-tests-text', () => {

  it('noemt de reden van elke soort test', () => {
    expect(reasonText({ kind: 'changed', source: '', commits: 0 })).toBe('changed in this branch');
    expect(reasonText({ kind: 'name', source: 'pkg/parser.go', commits: 0 })).toBe('name matches parser.go');
    expect(reasonText({ kind: 'co-change', source: 'pkg/parser.go', commits: 1 })).toBe('changed with parser.go in 1 commit');
    expect(reasonText({ kind: 'co-change', source: 'pkg/parser.go', commits: 40 })).toBe('changed with parser.go in 40 commits');
    expect(reasonText({ kind: 'line-change', source: 'pkg/parser.go', commits: 3 })).toBe('changed with the same lines of parser.go in 3 commits');
    expect(reasonText({ kind: 'line-change', source: 'pkg/parser.go', commits: 1 })).toBe('changed with the same lines of parser.go in 1 commit');
  });

  it('zet de redenen van een test achter elkaar', () => {
    const test: RelatedTest = {
      path: 'a_test.go',
      runnable: true,
      reasons: [{ kind: 'name', source: 'a.go', commits: 0 }, { kind: 'co-change', source: 'b.go', commits: 3 }],
    };

    expect(reasonsText(test)).toBe('name matches a.go; changed with b.go in 3 commits');
  });

  it('zegt hoeveel tests hier te draaien zijn, als dat er niet alle zijn', () => {
    expect(relatedSummary(1, 0)).toBe('1 test');
    expect(relatedSummary(3, 1)).toBe('3 tests, 2 can be run here');
  });
});
