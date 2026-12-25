<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="public/brand/logo-dark.svg">
    <img src="public/brand/logo.svg" width="64" alt="">
  </picture><br>
  Starbay Outpost’s website
</h1>

<p align="center">
  <a href="#run-locally">Run locally</a> &nbsp; ✦ &nbsp;
  <a href="AUTHORING.md">Write a chapter</a> &nbsp; ✦ &nbsp;
  <a href="#read-the-handbook-from-a-terminal">Docs for agents</a> &nbsp; ✦ &nbsp;
  <a href="../README.md#try-it">Try Outpost</a>
</p>

This folder builds the homepage and **Outpost’s Handbook** for `outpost.starbayhq.com`. You can try a session, review a plan and write a configuration in your browser. The demonstrations use a simulated server.
[Astro](https://astro.build) generates the static pages, [Svelte](https://svelte.dev) powers the interactive parts, and [Pagefind](https://pagefind.app) runs search in your browser. The live site uses [Cloudflare Web Analytics](https://developers.cloudflare.com/web-analytics/) to count visits and measure page speed.

## Run locally

You need Node.js 22.23.4 or newer and pnpm 12.30.1. Start at the root of the Outpost checkout. The site has its own lockfile and builds without Go or the files around it.

```sh
cd website
pnpm install --frozen-lockfile
pnpm build
pnpm dev
```

Open the [homepage](http://localhost:4321/) or [Outpost’s Handbook](http://localhost:4321/handbook/). Run `pnpm build` again to refresh search and the Markdown editions. Run the other commands from `website/` too.

| Command | What it does |
| --- | --- |
| `pnpm build` | Checks the quotes, builds the site and Markdown files into `dist/` and makes the search index |
| `pnpm preview` | Serves the built site |
| `pnpm check` | Checks types, links, quotes, terms, wording and the facts about Outpost |
| `pnpm check:dist` | Checks links, search and page details in the built files |
| `pnpm test` | Tests the built site in a browser. Run `pnpm exec playwright install chromium` once before |
| `pnpm shoot /` | Takes pictures of a page in light and dark, on a desktop and on a phone |
| `pnpm draw` | Draws the illustrations in `src/assets/art/` again |
| `pnpm source:sync` | Copies the commit of Outpost that the handbook describes into `.source/`, from this repository’s history |
| `pnpm facts` | Generates the output, plans and settings in `src/data/outpost/` from that copy |

## Read the handbook from a terminal

After a build, start with [the agent directory](http://localhost:4321/llms.txt). It lists the Outpost revision, and the link and size of each page. Fetch only the pages you need.

```sh
curl -fsS http://localhost:4321/llms.txt
curl -fsS http://localhost:4321/handbook/commands.md
```

Replace the final slash of a chapter’s address with `.md` for its Markdown edition. The entire book is at `/llms-full.txt`. These are static files. [The exporter](scripts/agent-docs.ts) reads the built HTML, including deep dives and the text version of each figure.

## Publish on Cloudflare

The [Wrangler configuration](wrangler.jsonc) names the Worker `outpost-website` and serves `dist/` at `outpost.starbayhq.com`. Keep that name and domain when connecting the Worker to Outpost.

Automatic builds require the [Cloudflare Workers & Pages GitHub App](https://developers.cloudflare.com/workers/ci-cd/builds/git-integration/github-integration/#repository-access) to have access to `starbayhq/outpost`. In the organization’s **Installed GitHub Apps**, choose **Configure** for that app. If **Repository access** is set to **Only select repositories**, include `outpost` in the list.

In [Workers Builds](https://developers.cloudflare.com/workers/ci-cd/builds/advanced-setups/), choose `starbayhq/outpost`, production branch `main` and root directory `website`. Use `pnpm build` for the build and `npx wrangler deploy` for deployment. Set the [include path](https://developers.cloudflare.com/workers/ci-cd/builds/build-watch-paths/) to `website/*` so changes elsewhere in Outpost can skip the build.

After pushing a change under `website/` to `main`, open the build history for `outpost-website`. Find the build triggered by your push, match its commit to the one you pushed and check that its version is serving traffic. Search [Outpost’s Handbook](https://outpost.starbayhq.com/handbook/) for “Little Arms” and open the Linux chapter.

Cloudflare builds without `.source/`, so run the [full source checks](AUTHORING.md#check-against-outpost) before you push.

## Where things are

```text
src/pages/index.astro   the homepage
src/pages/handbook/     the handbook’s front page, chapters and reference
src/data/handbook.ts    parts, chapters and the version of Outpost they describe
src/data/site.ts        names, descriptions and addresses
src/data/prompts.ts     prompts that several pages share
src/data/outpost/       facts generated from Outpost
src/content/chapters/   the text of the handbook
src/components/         header and footer, homepage, handbook, builder and figures
src/lib/                the simulated session and the configuration builder
src/styles/             colors, type and layout
scripts/                checks and tools
```

[AUTHORING.md](AUTHORING.md) explains how to write a chapter, test the site and follow a new version of Outpost.

## Quotes stay true

The handbook quotes Outpost’s code at one published commit, which can be older than the files around this folder. With a copy of that commit in `.source/`, every build compares the quotes and fails if one doesn’t match. A fresh clone builds without it and skips the check. [AUTHORING.md](AUTHORING.md#check-against-outpost) explains how to get it.

## Design

The site follows the Starbay design rules: the Starship Dawn and Starship Day palettes, Fraunces and Literata for reading, and Instrument Sans for controls. `src/styles/colors.css`, the fonts and everything in `public/brand/` are unchanged copies from Starbay’s branding files. Change them there first.

## License

The code and text are available under the [MIT License](../LICENSE). The Starbay names and logos are not part of it. The typefaces have their own license, the SIL Open Font License 1.1, in each folder of `src/assets/fonts/`.

The published scripts contain code from Astro, Svelte, Expressive Code and Pagefind. [src/pages/licenses.txt.ts](src/pages/licenses.txt.ts) publishes their notices at `/licenses.txt`. Add a package there when its code starts to reach the browser.
