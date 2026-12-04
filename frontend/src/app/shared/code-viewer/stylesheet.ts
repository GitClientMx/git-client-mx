/** Een `@font-face` met het font erin als data:-URL. Base64 kent geen `}`, dus het blok eindigt bij de eerste. */
const EMBEDDED_FONT = /@font-face\s*\{[^}]*url\(\s*["']?data:[^}]*\}/g;

/**
 * De stylesheet zonder ingebedde fonts. `font-src` van de CSP staat alleen eigen bestanden toe, en Chromium vraagt een data:-font
 * ook op als er verderop een andere definitie van hetzelfde font staat.
 */
export function withoutEmbeddedFonts(css: string): string {

  return css.replace(EMBEDDED_FONT, '');
}
