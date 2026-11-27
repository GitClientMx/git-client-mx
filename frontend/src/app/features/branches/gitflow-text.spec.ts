import { gitFlowSettings } from '../../testing/fake-backend';
import { conflictText, finishText, flowBranchOf, initText, startText } from './gitflow-text';

describe('git flow teksten', () => {

  const settings = gitFlowSettings();

  it('herkent een git-flow-branch aan het voorvoegsel uit de configuratie', () => {
    expect(flowBranchOf('feature/login', settings)).toEqual({ kind: 'feature', name: 'login' });
    expect(flowBranchOf('release/1.0', settings)).toEqual({ kind: 'release', name: '1.0' });
    expect(flowBranchOf('hotfix/1.0.1', settings)).toEqual({ kind: 'hotfix', name: '1.0.1' });
    expect(flowBranchOf('feature/', settings)).toBeNull();
    expect(flowBranchOf('main', settings)).toBeNull();
    expect(flowBranchOf('feat/x', gitFlowSettings({ feature: 'feat/' }))).toEqual({ kind: 'feature', name: 'x' });
    expect(flowBranchOf('feature/x', gitFlowSettings({ configured: false }))).toBeNull();
    expect(flowBranchOf('feature/x', null)).toBeNull();
  });

  it('zegt bij een start welke branch er komt en waarvandaan: een hotfix vanaf de productiebranch', () => {
    expect(startText('feature', 'login', settings).message).toBe('Creates feature/login from develop and switches to it.');
    expect(startText('release', '1.0', settings).message).toBe('Creates release/1.0 from develop and switches to it.');
    expect(startText('hotfix', '1.0.1', settings).message).toBe('Creates hotfix/1.0.1 from main and switches to it.');
  });

  it('noemt bij Finish van een feature één merge, bij een release de merges en de tag met het voorvoegsel', () => {
    const feature = finishText({ kind: 'feature', name: 'login' }, 'feature/login', settings).message;
    const release = finishText({ kind: 'release', name: '1.0' }, 'release/1.0', settings).message;

    expect(feature).toContain('Merges feature/login into develop with a merge commit');
    expect(feature).not.toContain('Tags');
    expect(release).toContain('Merges release/1.0 into main');
    expect(release).toContain('Tags main as v1.0 ("Release 1.0")');
    expect(release).toContain('Merges v1.0 back into develop');
  });

  it('laat bij Initialize elke sleutel zien, en zegt of develop gemaakt wordt', () => {
    const text = initText(gitFlowSettings({ configured: false, developExists: false })).message;

    expect(text).toContain('gitflow.branch.master = main');
    expect(text).toContain('gitflow.branch.develop = develop');
    expect(text).toContain('gitflow.prefix.versiontag = v');
    expect(text).toContain('Also creates the branch develop from main.');
    expect(initText(gitFlowSettings({ developExists: true })).message).toContain('develop already exists');
  });

  it('zegt bij een conflict wat klaar is en wat nog moet', () => {
    expect(conflictText([], ['Merge a into b'])).toContain('Nothing is done yet.');
    expect(conflictText(['Merged a into main'], ['Tag v1'])).toContain('Done: Merged a into main.\nStill to do: Tag v1.');
  });
});
