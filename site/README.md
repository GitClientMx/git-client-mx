# The Git Client MX guide

The user guide, built with [Astro Starlight](https://starlight.astro.build). It is in English;
the development docs in `../docs` are in Dutch. The plan behind it is
[PLAN-HANDLEIDING-WEBSITE.md](../docs/PLAN-HANDLEIDING-WEBSITE.md).

```bash
cd site
npm install
npm run dev       # http://localhost:4321/git-client-mx/ with live reload
npm run build     # static site in site/dist, and a check that every internal link is valid
npm run preview   # serve the build
```

## Writing a page

Add a Markdown file to `src/content/docs/` and list it in the `sidebar` in `astro.config.mjs`.
The file needs a `title` and a `description` in its front matter. Every page follows the same
four blocks: the problem in everyday words, how to use it, the `git` command underneath, and what
to do when it goes wrong.

Link to other pages with **relative** links (`../bisect/`, not `/bisect/`). Codeberg Pages serves
the site under `/git-client-mx/`, and an absolute link would miss that prefix. The build fails on a
link that leads nowhere.
