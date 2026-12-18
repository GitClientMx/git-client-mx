import { describe, expect, it } from 'vitest';

import { LocalThread, LocalThreadStatus, QueueFinding } from '../../core/wails/backend';
import { reviewNotes } from './review-notes';

function thread(over: Partial<LocalThread>): LocalThread {

  return { id: 't1', path: 'a.go', line: 3, endLine: 0, side: 'new', code: '', commit: '', body: 'Why?', created: new Date(), sent: new Date(0), manual: '', replies: [], ...over };
}

function status(state: string): LocalThreadStatus {

  return { id: 't1', state, auto: state, commit: '', subject: '', reason: '', manual: false };
}

describe('reviewNotes', () => {
  it('geeft niets zonder gekozen bestand', () => {
    expect(reviewNotes(null, [thread({})], [], [])).toEqual([]);
  });

  it('neemt alleen opmerkingen van het gekozen bestand', () => {
    const notes = reviewNotes('a.go', [thread({}), thread({ id: 't2', path: 'b.go' })], [status('open')], []);

    expect(notes.map((note) => note.id)).toEqual(['thread:t1']);
    expect(notes[0]).toMatchObject({ author: 'you', side: 'new', line: 3, badge: 'open' });
  });

  it('zet de antwoorden van de agent als notities van Claude onder het gesprek', () => {
    const notes = reviewNotes('a.go', [thread({ replies: [{ body: 'Kept on purpose.\nSee the test.', agent: '', created: new Date() }] })], [status('open')], []);

    expect(notes.map((note) => note.id)).toEqual(['thread:t1', 'reply:t1:0']);
    expect(notes[1]).toMatchObject({ author: 'claude', line: 3, badge: 'reply', text: 'Kept on purpose. See the test.' });
  });

  it('zet een reeks regels onder de laatste regel', () => {
    expect(reviewNotes('a.go', [thread({ line: 3, endLine: 7 })], [], [])[0].line).toBe(7);
  });

  it('toont bevindingen van Claude met hun ernst', () => {
    const findings: QueueFinding[] = [
      { severity: 'error', file: 'a.go', line: 9, message: 'Nil\ndereference' },
      { severity: 'info', file: 'a.go', line: 0, message: 'Overall fine' },
    ];

    expect(reviewNotes('a.go', [], [], findings)).toEqual([{ id: 'finding:0', author: 'claude', side: 'new', line: 9, text: 'Nil dereference', badge: 'error' }]);
  });
});
