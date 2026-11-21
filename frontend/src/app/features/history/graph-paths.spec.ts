import { EdgeKind, GraphRow } from '../../core/wails/backend';
import { graphColor, graphPaths, laneX } from './graph-paths';

describe('graphPaths', () => {
  it('trekt rechte lijnen recht en buigt bij een baanwissel', () => {
    const row: GraphRow = {
      column: 0,
      color: 0,
      width: 2,
      edges: [
        { from: 0, to: 0, kind: EdgeKind.EdgeTop, color: 0 },
        { from: 1, to: 0, kind: EdgeKind.EdgeTop, color: 1 },
        { from: 0, to: 1, kind: EdgeKind.EdgeBottom, color: 2 },
        { from: 2, to: 2, kind: EdgeKind.EdgeThrough, color: 3 },
      ],
    };

    expect(graphPaths(row)).toEqual([
      { color: 0, d: 'M 7 0 V 12' },
      { color: 1, d: 'M 21 0 Q 21 12 7 12' },
      { color: 2, d: 'M 7 12 Q 21 12 21 24' },
      { color: 3, d: 'M 35 0 V 24' },
    ]);
  });

  it('zet een baan in het midden van zijn kolom', () => {
    expect(laneX(0)).toBe(7);
    expect(laneX(3)).toBe(49);
  });

  it('geeft een kleurnummer vanaf 1000 de kleur van een agent', () => {
    expect(graphColor(1003)).toBe('var(--agent-lane-3)');
  });

  it('begint na acht kleuren opnieuw', () => {
    expect(graphColor(2)).toBe('var(--graph-2)');
    expect(graphColor(10)).toBe('var(--graph-2)');
  });
});
