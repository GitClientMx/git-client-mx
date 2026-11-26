import { PromptPart } from '../../core/wails/backend';
import { hasRemaining, keptText, lineId } from './struck';

function part(id: string, text: string, optional: boolean): PromptPart {

  return { id, label: id, text, optional, redactions: 0 };
}

describe('struck', () => {
  const diff = part('diff', 'een\ntwee\ndrie', true);
  const head = part('head', 'kop', false);

  it('noemt een regel zoals de backend: stuk#regel, vanaf 0', () => {
    expect(lineId(diff, 2)).toBe('diff#2');
  });

  it('laat een stuk staan zonder doorstrepen, en haalt losse regels weg', () => {
    expect(keptText(diff, new Set())).toBe('een\ntwee\ndrie');
    expect(keptText(diff, new Set(['diff#1']))).toBe('een\ndrie');
    expect(keptText(diff, new Set(['diff#0', 'diff#2']))).toBe('twee');
  });

  it('haalt een heel stuk weg, of een stuk waar niets leesbaars van overblijft', () => {
    expect(keptText(diff, new Set(['diff']))).toBeNull();
    expect(keptText(diff, new Set(['diff#0', 'diff#1', 'diff#2']))).toBeNull();
    expect(keptText(part('x', 'a\n\n', true), new Set(['x#0']))).toBeNull();
  });

  it('laat een stuk dat niet doorgestreept mag worden altijd staan', () => {
    expect(keptText(head, new Set(['head', 'head#0']))).toBe('kop');
  });

  it('zegt of er nog iets te lezen overblijft', () => {
    expect(hasRemaining([head, diff], new Set(['diff']))).toBe(false);
    expect(hasRemaining([head, diff], new Set(['diff#0']))).toBe(true);
    expect(hasRemaining([head], new Set())).toBe(true);
  });
});
