// Rendert het app-icon uit build/appicon.svg:
// - build/appicon.png (1024 px), waar `wails3 generate icons` het Windows- en macOS-icon van maakt;
// - public/favicon.ico (16, 32 en 48 px) voor de servermodus in de browser.
// Elke maat van de favicon wordt apart uit de vector gerasterd: scherper dan een verkleinde PNG.
//
// Daarna, in de root: wails3 task common:generate:icons
import { chromium } from '@playwright/test';
import { Buffer } from 'node:buffer';
import { readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';

const root = join(import.meta.dirname, '..', '..');
const svg = readFileSync(join(root, 'build', 'appicon.svg'));
const source = `data:image/svg+xml;base64,${svg.toString('base64')}`;

const browser = await chromium.launch({ channel: process.platform === 'win32' ? 'msedge' : undefined });

try {
  const page = await browser.newPage();

  const render = async (size) => {
    await page.setViewportSize({ width: size, height: size });
    await page.setContent(`<body style="margin:0"><img src="${source}" width="${size}" height="${size}" style="display:block"></body>`);
    await page.locator('img').evaluate((img) => img.decode());

    return page.screenshot({ omitBackground: true });
  };

  writeFileSync(join(root, 'build', 'appicon.png'), await render(1024));

  const favicon = [];

  for (const size of [16, 32, 48]) {
    favicon.push({ size, png: await render(size) });
  }

  writeFileSync(join(root, 'frontend', 'public', 'favicon.ico'), ico(favicon));
} finally {
  await browser.close();
}

console.log('build/appicon.png en frontend/public/favicon.ico bijgewerkt.');

// Een .ico met PNG's erin; dat lezen Windows (sinds Vista) en alle browsers.
function ico(images) {

  const header = Buffer.alloc(6 + 16 * images.length);
  header.writeUInt16LE(0, 0);
  header.writeUInt16LE(1, 2);
  header.writeUInt16LE(images.length, 4);

  let offset = header.length;

  images.forEach(({ size, png }, i) => {
    const entry = 6 + 16 * i;
    header.writeUInt8(size >= 256 ? 0 : size, entry);
    header.writeUInt8(size >= 256 ? 0 : size, entry + 1);
    header.writeUInt16LE(1, entry + 4);
    header.writeUInt16LE(32, entry + 6);
    header.writeUInt32LE(png.length, entry + 8);
    header.writeUInt32LE(offset, entry + 12);
    offset += png.length;
  });

  return Buffer.concat([header, ...images.map(({ png }) => png)]);
}
