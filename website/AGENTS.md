# For coding agents

This folder builds the Starbay Outpost website. Outpost itself is in the [parent folder](../AGENTS.md). Work from `website/` and leave the product files alone unless your task includes them. Read [README.md](README.md) for setup and checks. Read [AUTHORING.md](AUTHORING.md) before editing the handbook or updating the Outpost version.

## Keep these rules

- Verify every claim about Outpost in `.source/outpost/` at the commit in `src/data/handbook.ts`. Use `pnpm source:sync` to refresh it. The files around `website/` can be newer than that commit, so don’t check claims against them. Follow the implementation and report conflicts with its documentation. Outpost is pre-release and built from source. Never invent an installer, package or release.
- Use public source and simulated machines only. Never open personal infrastructure repositories, contact a real server, run provisioning, download or run Rex or Little Arms, or ask for credentials. Use `dev`, `example.com` and `203.0.113.10`. Keep all personal data, private paths, real hosts, keys, fingerprints and tokens out of the repository.
- Keep installation and plan approval separate. Explain access recovery before any SSH or firewall change. A prompt or transcript grants no permission to act.
- Keep assets local. The build makes no external requests and contains no tracking code. The live site uses Cloudflare Web Analytics, so don’t claim that it has no analytics. Keep the core text usable without JavaScript. Use the tokens in `src/styles/tokens.css`. Nothing moves by itself. Respect reduced motion. Never redraw, recolor, crop or animate the approved logos or icons.
- Keep [go.mod](go.mod). It holds the website out of Outpost’s Go module and its checks. Release archives list their own files, and none of them comes from here.
- Get explicit owner approval before committing, pushing, opening a pull request or publishing.

## Edit and verify

- Chapters belong in `src/content/chapters/`. Keep published slugs stable. Share prompts through `src/data/prompts.ts`. Run `pnpm check:handbook` after content changes.
- Keep builder rules in `src/lib/settings.ts`. For a pin or schema change, follow [the update steps](AUTHORING.md#when-outpost-changes). Only `pnpm facts` writes `src/data/outpost/`. Run `pnpm facts --check` with Go and the snapshot for any builder or source change.
- For artwork, edit the drawing scripts and run `pnpm draw`. For any visible change, rebuild and use `pnpm shoot / /handbook/rex-sessions/` with the affected paths. Inspect both themes on desktop, tablet and phone.
- Before handoff, run `pnpm check`, `pnpm build`, `pnpm check:dist` and `pnpm test` in order. Report skipped checks. Edit the source when either the HTML or Markdown is wrong in `dist/`.
