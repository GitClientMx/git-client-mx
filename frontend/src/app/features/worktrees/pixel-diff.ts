/** De pixels van een afbeelding: per pixel vier bytes (RGBA), rij voor rij, zoals `ImageData`. */
export interface Pixels {
  width: number;
  height: number;
  data: Uint8ClampedArray;
}

/** Een vlak in pixels, gemeten vanaf linksboven. */
export interface Area {
  x: number;
  y: number;
  width: number;
  height: number;
}

/** Het verschil tussen twee afbeeldingen; `width` en `height` omvatten ze allebei. */
export interface PixelDiff {
  width: number;
  height: number;
  changed: number;
  areas: Area[];
}

/** Veranderingen in aangrenzende tegels van deze maat vormen samen een vlak. */
const TILE = 16;

/** De uiterste veranderde pixels binnen een tegel. */
interface Bounds {
  left: number;
  top: number;
  right: number;
  bottom: number;
}

/** Of de pixel op (x, y) verschilt. Wat maar een van de twee heeft, verschilt; wat geen van beide heeft niet. */
function differs(before: Pixels, after: Pixels, x: number, y: number): boolean {

  const inBefore = x < before.width && y < before.height;
  const inAfter = x < after.width && y < after.height;

  if (!inBefore || !inAfter) {
    return inBefore || inAfter;
  }

  const from = (y * before.width + x) * 4;
  const to = (y * after.width + x) * 4;

  for (let channel = 0; channel < 4; channel++) {
    if (before.data[from + channel] !== after.data[to + channel]) {
      return true;
    }
  }

  return false;
}

function union(a: Bounds, b: Bounds): Bounds {

  return { left: Math.min(a.left, b.left), top: Math.min(a.top, b.top), right: Math.max(a.right, b.right), bottom: Math.max(a.bottom, b.bottom) };
}

/** Voegt tegels die elkaar raken, ook schuin, samen tot één vlak. Leegt `tiles`. */
function group(tiles: Map<number, Bounds>, columns: number): Area[] {

  const areas: Area[] = [];

  for (const [start, first] of tiles) {
    let bounds = first;
    const todo = [start];

    tiles.delete(start);

    for (let index = todo.pop(); index !== undefined; index = todo.pop()) {
      const column = index % columns;
      const row = Math.floor(index / columns);

      for (let y = row - 1; y <= row + 1; y++) {
        for (let x = Math.max(column - 1, 0); x <= Math.min(column + 1, columns - 1); x++) {
          const neighbour = tiles.get(y * columns + x);

          if (neighbour !== undefined) {
            bounds = union(bounds, neighbour);
            todo.push(y * columns + x);
            tiles.delete(y * columns + x);
          }
        }
      }
    }

    areas.push({ x: bounds.left, y: bounds.top, width: bounds.right - bounds.left + 1, height: bounds.bottom - bounds.top + 1 });
  }

  return areas.sort((a, b) => a.y - b.y || a.x - b.x);
}

/**
 * Vergelijkt twee afbeeldingen pixel voor pixel, exact en vanaf linksboven: de foto's zijn PNG's, dus
 * zonder compressieruis.
 */
export function diffPixels(before: Pixels, after: Pixels): PixelDiff {

  const width = Math.max(before.width, after.width);
  const height = Math.max(before.height, after.height);
  const columns = Math.ceil(width / TILE);
  const tiles = new Map<number, Bounds>();
  let changed = 0;

  for (let y = 0; y < height; y++) {
    for (let x = 0; x < width; x++) {
      if (!differs(before, after, x, y)) {
        continue;
      }

      const index = Math.floor(y / TILE) * columns + Math.floor(x / TILE);
      const pixel = { left: x, top: y, right: x, bottom: y };
      const bounds = tiles.get(index);

      changed++;
      tiles.set(index, bounds === undefined ? pixel : union(bounds, pixel));
    }
  }

  return { width, height, changed, areas: group(tiles, columns) };
}
