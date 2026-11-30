/**
 * Of twee waarden uit Go dezelfde inhoud hebben. Voor een signal dat een poller steeds opnieuw vult:
 * `signal(null, { equal: sameValue })` laat de oude waarde staan als er niets veranderd is, zodat
 * niets eronder opnieuw rekent of tekent. Bedoeld voor gewone data (objecten, lijsten, tekst, getallen,
 * datums), zoals de bindings die opleveren; geen klasse-instanties met eigen gedrag.
 */
export function sameValue(a: unknown, b: unknown): boolean {

  if (Object.is(a, b)) {
    return true;
  }

  if (typeof a !== 'object' || typeof b !== 'object' || a === null || b === null) {
    return false;
  }

  if (a instanceof Date || b instanceof Date) {
    return a instanceof Date && b instanceof Date && a.getTime() === b.getTime();
  }

  if (Array.isArray(a) || Array.isArray(b)) {
    return Array.isArray(a) && Array.isArray(b) && a.length === b.length && a.every((item, index) => sameValue(item, b[index]));
  }

  const left = a as Record<string, unknown>;
  const right = b as Record<string, unknown>;
  const keys = Object.keys(left);

  return keys.length === Object.keys(right).length && keys.every((key) => key in right && sameValue(left[key], right[key]));
}
