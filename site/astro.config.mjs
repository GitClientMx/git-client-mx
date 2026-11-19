// @ts-check
import { defineConfig } from 'astro/config';
import starlight from '@astrojs/starlight';
import starlightImageZoom from 'starlight-image-zoom';
import starlightLinksValidator from 'starlight-links-validator';

// Codeberg Pages serveert een repository onder https://<gebruiker>.codeberg.page/<repository>/.
// Daarom staat de site onder een subpad, en gebruiken de pagina's relatieve links.
export default defineConfig({
  site: 'https://martijnschimmel.codeberg.page',
  base: '/git-client-mx',
  integrations: [
    starlight({
      title: 'Git Client MX',
      description: 'The user guide of Git Client MX: what every feature does, and why you would want it.',
      logo: { src: './src/assets/logo.svg' },
      favicon: '/favicon.svg',
      customCss: ['./src/styles/custom.css'],
      social: [
        { icon: 'codeberg', label: 'Codeberg', href: 'https://codeberg.org/MartijnSchimmel/git-client-mx' },
      ],
      editLink: {
        baseUrl: 'https://codeberg.org/MartijnSchimmel/git-client-mx/_edit/main/site/',
      },
      // Een dode link laat de build falen. Relatieve links zijn hier de bedoeling: zie de opmerking bovenaan.
      // Een screenshot is verkleind tot de breedte van de pagina; met een klik wordt hij groot.
      plugins: [starlightImageZoom(), starlightLinksValidator({ errorOnRelativeLinks: false })],
      sidebar: [
        {
          label: 'Find out what happened',
          items: [
            { slug: 'bisect' },
            { slug: 'blame-and-line-history' },
            { slug: 'compare' },
          ],
        },
        {
          label: 'Fix mistakes',
          items: [
            { slug: 'merge-conflicts' },
            { slug: 'lost-and-found' },
            { slug: 'history-actions' },
            { slug: 'interactive-rebase' },
          ],
        },
        {
          label: 'Work with Claude Code',
          items: [
            { slug: 'agent-cockpit' },
            { slug: 'merge-queue' },
          ],
        },
        {
          label: 'Reference',
          items: [{ slug: 'glossary' }],
        },
      ],
    }),
  ],
});
