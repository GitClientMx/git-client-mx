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
        { label: 'Start here', items: [{ slug: 'getting-started' }, { slug: 'new-project' }, { slug: 'dossiers' }, { slug: 'features' }] },
        {
          label: 'Everyday work',
          items: [
            { slug: 'changes-and-commits' },
            { slug: 'history' },
            { slug: 'branches-and-sync' },
            { slug: 'git-flow' },
            { slug: 'repository-tab' },
            { slug: 'jira-and-linear' },
            { slug: 'submodules-and-lfs' },
            { slug: 'signed-commits' },
            { slug: 'apply-a-patch' },
            { slug: 'publish-to-a-forge' },
            { slug: 'repository-groups' },
            { slug: 'across-repositories' },
            { slug: 'search-in-files' },
            { slug: 'dictate' },
          ],
        },
        {
          label: 'Find out what happened',
          items: [
            { slug: 'bisect' },
            { slug: 'blame-and-line-history' },
            { slug: 'compare' },
            { slug: 'repository-insights' },
          ],
        },
        {
          label: 'Fix mistakes',
          items: [
            { slug: 'merge-conflicts' },
            { slug: 'diff-and-merge-tool' },
            { slug: 'lost-and-found' },
            { slug: 'command-log' },
            { slug: 'history-actions' },
            { slug: 'interactive-rebase' },
            { slug: 'repository-health' },
            { slug: 'git-config' },
          ],
        },
        {
          label: 'Work with Claude Code',
          items: [
            { slug: 'agent-cockpit' },
            { slug: 'merge-queue' },
            { slug: 'test-ahead' },
            { slug: 'stacked-pull-requests' },
            { slug: 'tests-in-wsl' },
            { slug: 'review-agent-work' },
            { slug: 'learn-from-agents' },
            { slug: 'mcp' },
            { slug: 'what-claude-sees' },
            { slug: 'claude-in-the-app' },
            { slug: 'other-ai-providers' },
          ],
        },
        {
          label: 'Reference',
          items: [
            { slug: 'shortcuts' },
            { slug: 'git-cheat-sheet' },
            { slug: 'logins-and-privacy' },
            { slug: 'glossary' },
          ],
        },
      ],
    }),
  ],
});
