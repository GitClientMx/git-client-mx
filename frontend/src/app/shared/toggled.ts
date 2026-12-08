/**
 * Een kopie van `set` met `value` erin of eruit, voor een signaal met een `Set`. Zonder `on` wisselt hij; met `on` zet hij
 * precies die stand.
 */
export function toggled<T>(set: ReadonlySet<T>, value: T, on = !set.has(value)): Set<T> {

  const next = new Set(set);

  if (on) {
    next.add(value);
  } else {
    next.delete(value);
  }

  return next;
}
