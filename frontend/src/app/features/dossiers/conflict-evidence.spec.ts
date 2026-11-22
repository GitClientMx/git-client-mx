import { OperationKind } from '../../core/wails/backend';
import { stepSummary } from '../../shared/dossier/dossier-step';
import { noIntents, runningOperation } from '../../testing/fake-backend';
import { conflictEvidence, conflictSteps, finishText, sideWishes } from './conflict-evidence';

describe('conflict-evidence', () => {

  it('zet Resolve aan de beurt zolang er een conflict is, daarna Finish', () => {
    expect(stepSummary(conflictSteps({ operation: runningOperation(), conflicted: ['src/api/server.ts'], staged: 1 }))).toBe('Resolve · 2 of 3');
    expect(stepSummary(conflictSteps({ operation: runningOperation(), conflicted: [], staged: 2 }))).toBe('Finish · 3 of 3');
  });

  it('noemt de bestanden met een conflict bovenaan, en daarna wat al klaar is en dat afbreken veilig is', () => {
    const evidence = conflictEvidence({ operation: runningOperation(), conflicted: ['src/api/server.ts', 'src/api/routes.ts'], staged: 3 });

    expect(evidence.map((item) => item.heading)).toEqual(['2 files with a conflict', '3 other files ready', 'Safe to try']);
    expect(evidence[0].detail).toBe('server.ts and routes.ts');
  });

  it('zegt bij een rebase welke stap het is, en wat Continue dan doet', () => {
    const rebase = runningOperation({ kind: OperationKind.OperationRebase, step: 2, total: 5 });
    const evidence = conflictEvidence({ operation: rebase, conflicted: [], staged: 0 });

    expect(evidence.map((item) => item.heading)).toEqual(['All conflicts resolved', 'Step 2 of 5', 'Safe to try']);
    expect(evidence[0].detail).toBe('Continue goes on with the next commit of the rebase');
    expect(conflictSteps({ operation: rebase, conflicted: [], staged: 0 })[0].title).toBe('Step 2 of 5');
    expect(finishText(runningOperation())).toBe('Complete merge makes the merge commit');
  });

  it('geeft per kant de eerste wens, en niets zonder notities', () => {
    const intents = noIntents();

    expect(sideWishes(intents, 'main', 'feature')).toEqual([]);
    expect(sideWishes(null, 'main', 'feature')).toEqual([]);

    intents.theirs.entries.push({ source: 'note', text: 'Cache GET responses for 30 seconds', approach: '', commit: 'abc1234' });

    expect(sideWishes(intents, 'main', 'agent/tide-cache')).toEqual([{ label: 'agent/tide-cache', text: 'Cache GET responses for 30 seconds' }]);
  });
});
