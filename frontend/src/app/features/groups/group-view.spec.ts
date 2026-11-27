import { AcrossLocal, AcrossRepository, Group } from '../../core/wails/backend';
import { acrossRepository } from '../../testing/fake-backend';
import { groupLine, groupSentence, stateChips } from './group-view';

function state(path: string, local: Partial<AcrossLocal> = {}): AcrossRepository {

  const base = acrossRepository(path);

  return { ...base, local: { ...(base.local as AcrossLocal), ...local } };
}

const GROUP: Group = {
  name: 'extensions',
  folders: [
    { path: 'C:\\p\\summarize', name: 'summarize', status: 'ok' },
    { path: 'C:\\p\\adblocker', name: 'adblocker', status: 'ok' },
    { path: 'C:\\p\\favorites', name: 'favorites', status: 'ok' },
  ],
};

describe('group-view', () => {
  it('geeft per repository de branch, schoon of veranderd, en wat er te pushen of te pullen is', () => {
    expect(stateChips(state('C:\\p\\a')).map((chip) => chip.text)).toEqual(['main', 'clean', 'in sync']);
    expect(stateChips(state('C:\\p\\a', { changes: 3, ahead: 1, behind: 2 })).map((chip) => `${chip.text}:${chip.tone}`)).toEqual([
      'main:branch',
      '3 changes:warn',
      '1 to push:warn',
      '2 to pull:warn',
    ]);
    expect(stateChips(state('C:\\p\\a', { upstream: '' })).map((chip) => chip.text)).toEqual(['main', 'clean', 'no upstream']);
  });

  it('zegt in één regel en één zin hoe de groep erbij staat', () => {
    const states = new Map([
      ['C:\\p\\summarize', state('C:\\p\\summarize')],
      ['C:\\p\\adblocker', state('C:\\p\\adblocker')],
      ['C:\\p\\favorites', state('C:\\p\\favorites', { ahead: 1 })],
    ]);

    expect(groupLine(GROUP, states)).toBe('all clean · 1 to push');
    expect(groupSentence(GROUP, states)).toBe('3 repositories, all clean. favorites has 1 commit to push.');

    states.set('C:\\p\\summarize', state('C:\\p\\summarize', { changes: 2 }));
    states.set('C:\\p\\adblocker', state('C:\\p\\adblocker', { changes: 1 }));

    expect(groupLine(GROUP, states)).toBe('2 with changes · 1 to push');
    expect(groupSentence(GROUP, states)).toBe('3 repositories. summarize and adblocker have changed files. favorites has 1 commit to push.');
  });

  it('zegt dat hij nog kijkt, of dat de groep leeg is', () => {
    expect(groupLine(GROUP, new Map())).toBe('looking…');
    expect(groupLine({ name: 'empty', folders: [] }, new Map())).toBe('empty');
  });
});
