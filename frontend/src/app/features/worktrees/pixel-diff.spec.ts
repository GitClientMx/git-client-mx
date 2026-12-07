import { diffPixels, Pixels } from './pixel-diff';

/** Een witte afbeelding met zwarte pixels op de genoemde plekken. */
function picture(width: number, height: number, black: [number, number][] = []): Pixels {

  const data = new Uint8ClampedArray(width * height * 4).fill(255);

  for (const [x, y] of black) {
    data.fill(0, (y * width + x) * 4, (y * width + x) * 4 + 3);
  }

  return { width, height, data };
}

describe('diffPixels', () => {
  it('vindt niets in gelijke afbeeldingen', () => {
    expect(diffPixels(picture(40, 30), picture(40, 30))).toEqual({ width: 40, height: 30, changed: 0, areas: [] });
  });

  it('ziet ook een verschil van één in alleen het alfakanaal', () => {
    const after = picture(4, 4);

    after.data[3] = 254;

    expect(diffPixels(picture(4, 4), after).areas).toEqual([{ x: 0, y: 0, width: 1, height: 1 }]);
  });

  it('houdt vlakken die ver uit elkaar liggen apart, strak om de veranderde pixels', () => {
    const diff = diffPixels(picture(100, 100), picture(100, 100, [[2, 3], [5, 7], [90, 80]]));

    expect(diff.changed).toBe(3);
    expect(diff.areas).toEqual([{ x: 2, y: 3, width: 4, height: 5 }, { x: 90, y: 80, width: 1, height: 1 }]);
  });

  it('voegt veranderingen in aangrenzende tegels samen, ook schuin', () => {
    expect(diffPixels(picture(64, 64), picture(64, 64, [[31, 15], [32, 16]])).areas).toEqual([{ x: 31, y: 15, width: 2, height: 2 }]);
    expect(diffPixels(picture(64, 64), picture(64, 64, [[16, 15], [15, 16]])).areas).toEqual([{ x: 15, y: 15, width: 2, height: 2 }]);
  });

  it('verbindt de rechterrand niet met de linkerrand van de volgende rij tegels', () => {
    expect(diffPixels(picture(48, 48), picture(48, 48, [[47, 0], [0, 16]])).areas).toHaveLength(2);
  });

  it('markeert wat alleen de grotere afbeelding heeft', () => {
    const diff = diffPixels(picture(10, 10), picture(10, 14));

    expect(diff).toEqual({ width: 10, height: 14, changed: 40, areas: [{ x: 0, y: 10, width: 10, height: 4 }] });
  });

  it('telt de hoek die geen van beide heeft niet mee', () => {
    // De een is breder, de ander hoger: twee stroken van 2 × 4 verschillen, de hoek van 2 × 2 bestaat niet.
    expect(diffPixels(picture(6, 4), picture(4, 6)).changed).toBe(16);
  });
});
