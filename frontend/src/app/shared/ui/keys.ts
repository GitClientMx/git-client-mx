/** Wat de toetsen in een zoekveld met een lijst eronder doen. */
export interface ListKeys {
  /** Hoeveel regels er zijn. */
  count: number;
  /** De gekozen regel. */
  active: number;
  /** Kiest een andere regel; de pijltjes lopen rond. */
  move: (index: number) => void;
  enter?: () => void;
  /** Zonder dit laat de lijst Escape door, bijvoorbeeld aan de dialoog eromheen. */
  escape?: () => void;
}

/**
 * Pijltjes, Enter en Escape voor een combobox met een lijst; de focus blijft in het veld.
 *
 * @returns of de toets voor de lijst was (dan is hij ook `preventDefault`).
 */
export function listKeys(event: KeyboardEvent, keys: ListKeys): boolean {

  const { count, active } = keys;
  const action = {
    ArrowDown: () => keys.move(count === 0 ? 0 : (active + 1) % count),
    ArrowUp: () => keys.move(count === 0 ? 0 : (active - 1 + count) % count),
    Enter: keys.enter,
    Escape: keys.escape,
  }[event.key];

  if (action === undefined) {
    return false;
  }

  event.preventDefault();
  action();

  return true;
}

/**
 * Pijltjes, Home en End op een tabblad: kiest het volgende (rondlopend) en zet de focus erop. `vertical` laat ook
 * omhoog en omlaag tellen.
 * `domId` geeft het id van de tabknop bij een tab; die wordt binnen de `tablist` gezocht.
 *
 * @returns de gekozen tab, of `null` als de toets er niet voor was.
 */
export function tabKey<Id extends string>(
  event: KeyboardEvent,
  ids: readonly Id[],
  current: Id,
  domId: (id: Id) => string,
  vertical = false,
): Id | null {

  const index = ids.indexOf(current);
  const steps: Partial<Record<string, number>> = { ArrowRight: index + 1, ArrowLeft: index - 1, Home: 0, End: ids.length - 1 };

  if (vertical) {
    steps['ArrowDown'] = index + 1;
    steps['ArrowUp'] = index - 1;
  }

  const target = steps[event.key];

  if (target === undefined) {
    return null;
  }

  event.preventDefault();

  const next = ids[(target + ids.length) % ids.length];
  const tab = event.currentTarget as HTMLElement | null;
  const list = tab?.closest('[role="tablist"]') ?? tab?.parentElement;

  list?.querySelector<HTMLElement>(`[id="${domId(next)}"]`)?.focus();

  return next;
}
