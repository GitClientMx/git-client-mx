import { EdgeKind, GraphRow } from '../../core/wails/backend';

/** Breedte van een baan in de graph, in pixels. */
export const LANE_WIDTH = 14;
/** Hoogte van een rij in de commitlijst, in pixels; gelijk aan --history-row-height. */
export const ROW_HEIGHT = 24;
/** Straal van een commit-bolletje. */
export const NODE_RADIUS = 4;

/** Eén lijn in een rij, als SVG-pad. */
export interface GraphPath {
  d: string;
  color: number;
}

/** Het midden van baan `lane`. */
export function laneX(lane: number): number {

  return lane * LANE_WIDTH + LANE_WIDTH / 2;
}

/**
 * Zet de lijnen van een rij om in SVG-paden. Een rechte lijn blijft recht; een lijn die van baan
 * wisselt, buigt met een kwadratische curve, zodat de graph niet hoekig oogt.
 */
export function graphPaths(row: GraphRow): GraphPath[] {

  const middle = ROW_HEIGHT / 2;

  return row.edges.map((edge) => {
    const from = laneX(edge.from);
    const to = laneX(edge.to);

    switch (edge.kind) {
      case EdgeKind.EdgeTop:
        return { color: edge.color, d: from === to ? `M ${from} 0 V ${middle}` : `M ${from} 0 Q ${from} ${middle} ${to} ${middle}` };
      case EdgeKind.EdgeBottom:
        return { color: edge.color, d: from === to ? `M ${from} ${middle} V ${ROW_HEIGHT}` : `M ${from} ${middle} Q ${to} ${middle} ${to} ${ROW_HEIGHT}` };
      default:
        return { color: edge.color, d: `M ${from} 0 V ${ROW_HEIGHT}` };
    }
  });
}

/** Kleurnummers vanaf hier zijn agent-kleuren (zie agent-lanes.ts); gelijk aan AGENT_COLOR_BASE. */
const AGENT_BASE = 1000;

/**
 * De CSS-kleur van baan-kleur `color`; het palet heeft acht kleuren en begint daarna opnieuw. Een
 * kleurnummer vanaf 1000 is de vaste kleur van een agent (--agent-lane-n).
 */
export function graphColor(color: number): string {

  if (color >= AGENT_BASE) {
    return `var(--agent-lane-${(color - AGENT_BASE) % 8})`;
  }

  return `var(--graph-${color % 8})`;
}
