import { Structure } from '../core/wails/backend';

/** Een structuur zonder verplaatsingen of herformatteringen; `overrides` voegt toe wat de test nodig heeft. */
export function noStructure(overrides: Partial<Structure> = {}): Structure {

  return { moved: [], reformatted: [], blocks: [], lines: [], functions: [], movedLines: 0, tooLarge: false, ...overrides };
}
