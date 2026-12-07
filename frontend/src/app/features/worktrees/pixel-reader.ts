import { Injectable } from '@angular/core';

import { Pixels } from './pixel-diff';

/** Haalt de pixels uit een data-URL via een canvas dat niet in de pagina komt. */
@Injectable({ providedIn: 'root' })
export class PixelReader {

  async read(source: string): Promise<Pixels> {

    const image = new Image();

    image.src = source;
    await image.decode();

    const canvas = document.createElement('canvas');

    canvas.width = image.naturalWidth;
    canvas.height = image.naturalHeight;

    const context = canvas.getContext('2d', { willReadFrequently: true });

    if (context === null) {
      throw new Error('no 2D canvas');
    }

    context.drawImage(image, 0, 0);

    return context.getImageData(0, 0, canvas.width, canvas.height);
  }
}
