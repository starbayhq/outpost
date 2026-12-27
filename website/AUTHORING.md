# Writing Outpost’s Handbook

Read this before you write or change a chapter, whether you are a person or a coding agent. Run the commands from `website/`.

## Who reads it

- **People who want a server like this.** They can use a terminal. They may not know what lingering, a pinned digest or a rootless daemon is.
- **People who run or change Outpost.** They want limits, the order of events, failure cases and file names.
- **Coding agents.** They fetch one page as Markdown and act on it. They need exact commands, the machine each one belongs to, and a clear line between looking and changing.

The main text serves the first group and never depends on a deep dive. The deep dives are for the second. What helps the third helps everyone: one page answers one question, and every command says where it runs.

## Check every fact

The handbook describes one version of Outpost. Its commit is in `src/data/handbook.ts`, and `pnpm source:sync` copies that commit to `.source/outpost/`. **That copy is the only source for what Outpost does.** The code around `website/` can be newer. [Set up the source checks](#check-against-outpost) before you start. A build without the snapshot skips the comparison.

1. **Find the line before you write the sentence.** That goes for every default, limit, path, order of steps, message, exit code and result of a failure. If you can’t find it, leave it out.
2. **When Outpost’s documents and its code disagree, follow the code** and report the difference.
3. **Never type output by hand.** `<Transcript>` shows what the program prints. `pnpm facts` generates it with Outpost’s own simulated server.
4. **Copy numbers, names and versions from the code** or from `src/data/outpost/`, not from memory and not from another chapter.
5. **Quote code exactly.** Mark quotes as shown under [Code](#code) and [Figures](#figures). With the snapshot present, the build fails if a marked quote differs.
6. **Cite what matters.** A `<Source>` beside a sentence names the file to open first. One per paragraph is enough, and a paragraph that only sets the scene needs none. Never give line numbers. Name the function or the constant, so that a reader can search for it.
7. **Describe other people’s software by its own documentation.** Rex, Little Arms, Docker, mise, LazyVim and Tailscale change without us. Say what Outpost installs, describe the few steps a reader needs, and link to the project for the rest. Say which version Outpost pins when newer documents describe something else.
8. **Only read.** Never run Outpost against a machine, connect to a server, or download or run Rex or Little Arms while you research.
9. **Keep private things out.** The account is `dev`, the server is `203.0.113.10`, a domain is `example.com`, the project is `~/projects/pantry`. No real names, hosts, keys, fingerprints or tokens.

Say what was tested only when you know who tested it and how. Outpost’s own test suite covers the simulated server. It says nothing about a provider, a desktop or a phone.

## Write like Starbay

Write like an engineer describing software they enjoy using every day. Plain, concrete, honest, personal and understated.

- **Start where the reader is.** “You have an address and a root login.” Then the first step.
- **Say what something does before you say why it is good.** Better, let the reader decide whether it is good.
- **Use ordinary words and short sentences.** One idea per paragraph, two to four sentences.
- **Give the plain word first, then the term.** “Your services keep running after you log out. Linux calls that *lingering*.” Then keep to that term.
- **Say why.** If you describe a check, say what would go wrong without it.
- **Say what stays with the reader.** Outpost doesn’t make backups, roll back or remove things. Say so where it matters, without apologizing.
- **Talk to one reader** as *you*. The program is *Outpost*. The account is *the developer account* or `dev`. Say *Starbay Outpost* once per page at most.

And avoid these:

- **Praise and filler.** Powerful, seamless, effortless, robust, comprehensive, simply, of course, under the hood. `pnpm check:handbook` has the list.
- **Dashes as punctuation.** Use a comma, a colon or two sentences.
- **Straight quotes in text.** Write “these” and ‘this one’. Code keeps its straight quotes.
- **Space talk.** Instructions, commands and settings have ordinary names. No missions, launches or crews.
- **Saying what something is not,** unless a reader is likely to think so.
- **Groups of three for the rhythm.** List what there is.
- **Paragraphs that repeat the one before,** and sentences copied from Outpost’s documents.
- **History.** Describe Outpost as it is. Don’t write about earlier versions, other names, what is new or what changed.

Use sentence case for headings and American spelling. *Set up*, *log in* and *sign in* are verbs. *Setup*, *login* and *sign-in* are nouns.

Link each mention of [Starbay](https://www.starbayhq.com), [Pilot](https://pilot.starbayhq.com) and [Deck](https://deck.starbayhq.com) to its site. *Starbay Outpost* is the name of this product and needs no link. `pnpm check:dist` checks individual mentions in the built pages.

## Safety comes before the step

- **Every command says where it runs.** On your computer, on the server as root, or on the server as `dev`. See [Code](#code).
- **Mark every command that changes a server** with `changes`. Inspection commands don’t get the mark.
- **Installing and applying are two approvals.** Never put them into one step, one block or one prompt.
- **Show the way back first.** A page with an SSH or firewall change has `<Access />` before that change.
- **Never ask for a secret.** Say where the reader types it, and that nobody else needs to see it.

## A chapter

A chapter is one file, `src/content/chapters/<slug>.mdx`. Its title, part, one-line summary, kind and effect are in `src/data/handbook.ts`, so don’t repeat them. The front matter has the files it describes and the glossary terms it introduces:

```mdx
---
sources:
  - internal/cli/confirmation.go
  - docs/cli.md
terms:
  - id: plan-id
    term: Plan ID
    definition: A fingerprint of the running program, parsed settings and ordered pending changes. A build bound to a machine also includes its name and system ID.
---
```

`sources` has one to nine paths, the most useful first. Aim for two to seven. A folder ends with a slash. They become the list “In the source” at the end of the page. Omit `terms` if the chapter introduces none. This example uses a term already defined in [Approval](src/content/chapters/approval.mdx).

There are three kinds. Each has its own order:

| Kind | Order | Length |
| --- | --- | --- |
| `guide`: gets something done | `<Lede>`, `<Before>`, the text with its steps, `<Check>`, `<Recap>` | 400 to 1,400 words |
| `explain`: answers how or why | `<Lede>`, `<Learn>`, the text, `<Recap>`, `<Quiz>` | 700 to 1,600 words |
| `reference`: for looking things up | `<Lede>`, the text | as long as it needs |

Deep dives come on top, with at most 1,300 extra words in one chapter. The checker warns about length and fails on missing or out-of-order parts. When a chapter is done at 500 words, it is done.

- **Lede.** One to three sentences that start with a moment or a place. Not with a definition, and not with “in this chapter”.
- **Before.** What the reader has to have, and on which computer they sit. Link to the page that gets them there.
- **Learn.** Two to four things a reader will understand, as a list.
- **Steps.** Numbered steps inside `<Steps>`. A step starts with what to do, then the command, then what it does or what to look for.
- **Check.** How the reader sees that it worked: a command that only looks, and what it prints.
- **Recap.** Two to four sentences to keep, as a list.
- **Headings.** `##` for sections, `###` rarely. State a fact or name a thing: “A second login proves the keys work”, not “Verification”.
- **Links.** End the path with a slash, before any fragment, as in `[lingering](/handbook/rex-sessions/#lingering-keeps-the-server-alive)`. Link a chapter the first time you lean on it.
- **Last paragraph.** Say which question is left open, or what to do next, and link to the page that has it.
- **Terms.** Define a term once, in the chapter that explains it best. Mark its first use in any chapter with `<Term id="plan-id">plan ID</Term>`.
- **Quiz.** Ask three questions about consequences. “Your laptop’s battery dies during a test run. What does the server do?” Give `<Quiz>` a `questions` array of `{ q, options, answer, why }`. Each question has three or four options. The first has index 0. Set `answer` to the index of the right one and explain it in `why`. Vary the position of the right answer. See [the quiz at the end of the first chapter](src/content/chapters/what-outpost-does.mdx).

| In the main text | In a deep dive |
| --- | --- |
| What happens, and why | How, and in which function |
| The usual way | Edge cases, races and failures |
| Defaults | Ranges, limits and how to change them |
| One sentence about a trade-off | The alternatives and what each would cost |

## Text components

All of these work without an import. For block components, leave an empty line after the opening tag and before the closing one so the text between them is read as Markdown. Keep inline tags such as `<Term>` in the sentence. Text marked *rich* can contain `` `code` ``, `**strong**`, `*emphasis*` and `[links](/handbook/rex-sessions/)`, and nothing else.

| Component | Use |
| --- | --- |
| `<Lede>`, `<Before>`, `<Learn>`, `<Check>`, `<Recap>` | The parts of a chapter, see above |
| `<Steps>` | Around a numbered list with commands |
| `<Access />` | *Keep a way back in.* The three things to do before a change to SSH or the firewall. Text inside it adds what is special about this page |
| `<Callout type="key" title="…">` | *Key idea.* The sentence to remember. One or two per page |
| `<Callout type="plain">` | *In plain words.* A comparison, then the real mechanism |
| `<Callout type="gotcha">` | *Watch out.* A surprise that costs people time |
| `<Callout type="try">` | *Try it.* A safe command or something to look at |
| `<Callout type="history">` | *Why it is this way.* A decision and its cost |
| `<Callout type="note">` | Anything else that has to stand apart. Rare |
| `<DeepDive title="…">` | A deep dive. The title tells a reader whether to open it |
| `<Aside>` | A short remark in the margin |
| `<Figure caption="…" wide>` | Gives a figure its number and caption. The caption says what to notice. `wide` uses the space beside the text |
| `<Source file="internal/engine/plan.go" />` | A citation. An optional `label` replaces the file name in the link |
| `<Term id="plan-id">` | The first use of a glossary term |
| `<Layer name="root">` | A name in the color of its place, when the text refers to a box in a figure |
| `<Kbd>` | A key |

### What Outpost prints, says and pins

| Component | Shows |
| --- | --- |
| `<Transcript name="plan" />` | A command and its output on a simulated server. `lines="1-4,9"` selects lines of standard output and marks gaps. Standard error stays visible. `short` lets a long transcript scroll. See `src/data/outpost/transcripts/index.json` for names |
| `<Prompt id="new-server" />` | A prompt to copy into a coding agent, from `src/data/prompts.ts` |
| `<Command name="plan" />` | Help for one command, with the shared options left out. `<Command />` shows the general help |
| `<Settings />`, `<Refusals />` | Every setting, and what the parser says about files it refuses |
| `<ExitCodes />` | The exit codes |
| `<Tools />`, `<Packages list="core" />`, `<Packages list="docker" />` | The pinned tools with their digests, and the packages from apt |
| `<Findings />` | What the doctor looks at. The words are in `src/data/findings.ts` |
| `<Fields of="report" />` | The fields of a JSON report: `report`, `summary`, `resource`, `operation`, `finding`, `measurements`, `last`, `tool` or `job`. The words are in `src/data/report-fields.ts` |
| `<GoApi package="outpost" names={['Main']} />` | Go declarations with their comments |
| `<ConfigBuilder />` | The configuration builder from the homepage |

### Code

Commands:

````mdx
```bash where="computer"
starbay-outpost version
```
````

- `where` is `computer`, `root` or `dev`. Every block of commands has one. One block never mixes two machines or two accounts.
- Add the bare flag `changes` to a block that changes the server, as in `bash where="root" changes`. The heading will say “Changes the server”.
- Write the command without a `$`. Show output with `<Transcript>`. For the output of other programs, use a ```` ```text ```` block and keep it to what matters.
- `pnpm check:handbook` checks recognized `starbay-outpost` command names and flags against the saved help. It catches some missing `changes` flags. It doesn’t run the examples or check every argument. Review each command yourself.

Quotes:

````mdx
```go title="internal/engine/plan.go" source
type PendingRow struct {
	resources.Resource
	resources.Inspection
}
```
````

- `title` is the path in Outpost’s repository, and the bare flag `source` says that the block quotes it. Only whitespace may differ. A line with only `// …` or `# …` stands for what you left out.
- Keep a quote under 25 lines, about 88 characters wide.
- Code that isn’t a quote needs no `source`. Give it a title that says what it is, such as `title="An example component"`, and never let it look like Outpost’s own code.

## Figures

Each interactive figure below takes an `id` unique in the chapter and a `title`. Each also has a plain version for print, search, coding agents and browsers without JavaScript. See [the component types](src/components/interactive/types.ts) for all the fields. The optional `<Figure>` wrapper takes a caption. A new interactive part needs `client:visible={ahead}` from [src/lib/islands.ts](src/lib/islands.ts), so that its code arrives before the reader does.

A `layer` is the place where something runs or is kept, and gives it its color: `laptop`, `agent`, `outpost`, `root`, `dev`, `rex`, `store` for files on the server’s disk, and `outside` for providers and the internet.

Choose a figure that shows what text can’t: an order of events, what is inside what, a choice and its results. One or two is common, and none is better than a decorative one. If a table does the job, use a table.

### Walkthrough: who does what, and when

```mdx
export const approve = {
  lanes: [
    { id: 'you', label: 'You', layer: 'laptop' },
    { id: 'outpost', label: 'Outpost', layer: 'outpost' },
    { id: 'host', label: 'Server', layer: 'root' }
  ],
  steps: [
    { from: 'you', to: 'outpost', label: 'plan',
      title: 'You ask for a plan',
      body: 'Outpost reads the machine. **Nothing changes.**' }
  ]
};

<Walkthrough id="approve" title="Asking for a plan" {...approve} />
```

- Use three to seven `lanes`, each with a label of one or two words. For six or more, wrap the figure in `<Figure wide caption="…">`.
- Six to twelve `steps` is a good length. `label` is the few words on the arrow. The `title` and `body` (*rich*) explain it. Use `kind` to set `call` (the default), `reply`, `event` for something sent without being asked, or `store` for a write to disk. Matching `from` and `to` give `self` automatically. `code: { file, text, lang }` adds a quote. With the snapshot present, the build checks it.
- `scenarios: [{ id, label, steps }]` instead of `steps` tells more than one story with the same lanes, for example with and without a failure.

### Explorer: what is inside what

```mdx
<Explorer id="places" title="Where things run" root={{
  id: 'server', label: 'Your server', kind: 'machine', body: '…',
  children: [
    { id: 'rex', label: 'Rex', tag: 'one server process', kind: 'process', layer: 'rex', body: '…' },
    { id: 'shell', label: 'Bash', kind: 'process', layer: 'dev', body: '…' }
  ]
}} relations={[{ from: 'rex', to: 'shell', label: 'keeps running' }]} />
```

A box is `{ id, label, tag?, kind?, layer?, path?, body?, children?, row? }`. `kind` is `machine`, `process`, `folder`, `file`, `service`, `network`, `container` or `person`. `row` puts the children side by side. Use at most four levels and 25 boxes. `start` is the box that is open first.

### FileTree: folders and files

```mdx
<FileTree id="files" title="What Outpost keeps on the server" root={[
  { name: '/etc/outpost/', open: true, note: 'yours to edit', children: [
    { name: 'config.toml', layer: 'store', note: 'the description of the machine', body: '…' }
  ] }
]} />
```

`note` always shows. `body` (*rich*) shows when someone selects the line.

### Anatomy: a command, a file or a message, piece by piece

```mdx
<Anatomy id="row" title="The start of a plan row" lang="text" parts={[
  { text: '  pending  ' },
  { text: 'core/apt-packages:tools', id: 'id', label: 'The ID', body: '…' }
]} />
```

The parts form the whole text, so include the spaces and line breaks. Give an annotated part all three fields `id`, `label` and `body`. For a quote from a source file, set `source={{ file: '…' }}` to its path. For terminal output like the example above, copy the text from a generated transcript and check it again when the pin changes.

### Compare: alternatives side by side

```mdx
<Compare id="ways-in" title="Two ways to open a shell"
  columns={[
    { id: 'ssh', label: 'Plain SSH', layer: 'laptop' },
    { id: 'rex', label: 'Rex client', layer: 'rex' }
  ]}
  rows={[{ label: 'Can I return to a running Rex shell?', cells: {
    ssh: { text: 'A new login opens a separate shell.', tone: 'no' },
    rex: { text: 'Select the same session.', tone: 'yes' }
  } }]} />
```

A cell is text (*rich*) or `{ text, tone }` with `yes`, `no`, `partial` or `warn`. `group` on a row starts a group. Give the comparison `filters={[{ id, label }]}` and matching rows `tags: [id]` to let people narrow it down. Three or more columns need `<Figure wide caption="…">`.

### A drawing of your own

When nothing fits, draw an SVG inside `<Figure>` with the colors in `src/styles/tokens.css`, `font-family: var(--interface)`, `role="img"` and an `aria-label` that describes it. It has to be readable at 360 px and in both themes.

## Before you hand over a chapter

Use the [full source checks](#check-against-outpost) and the [browser setup](#test-the-site). Replace `rex-sessions` with your chapter’s slug.

```sh
pnpm check:handbook rex-sessions
pnpm check
pnpm build
pnpm check:dist
pnpm test
pnpm shoot /handbook/rex-sessions/
```

The single-chapter check warns about undefined terms. The full check treats them as errors. The build also checks quotes in figures, and `pnpm check:dist` checks links to sections in both editions. Read the built Markdown and look at the pictures in `shots/`.

Then have somebody who didn’t write the chapter check it against `.source/outpost/`.

1. **Text.** Every default, limit, path, name, version and exit code. Every “first” and “then”. Every “always”, “never” and “only”. Everything about failures, logouts and restarts.
2. **Commands.** The machine, the account, the folder, the order, and whether it changes anything. Would it work if somebody typed it?
3. **Figures.** Most mistakes hide here: who calls whom, in which order, and every note and cell.
4. **Quiz.** The marked answer is right, the others are wrong and the explanation is true.
5. **Citations.** The file supports the sentence.

Fix a mistake with the smallest change that makes the sentence true.

## Test the site

Install Playwright’s headless Chromium once, and again when the Playwright version changes.

```sh
pnpm exec playwright install chromium --only-shell
```

Run these in order so the last two commands see the current build.

```sh
pnpm check
pnpm build
pnpm check:dist
pnpm test
```

- `pnpm check` runs Astro and Svelte diagnostics, the handbook checks and `pnpm facts --check`. Use `pnpm check:handbook rex-sessions` for one chapter’s structure, wording, terms, citations, links and command examples. Omit the slug to check all chapters, prompt commands and reference coverage.
- `pnpm check:dist` checks local links and fragments in HTML and Markdown, search, metadata, the sitemap and agent editions. It scans for wrong spellings of Starbay, private details and external requests. It doesn’t visit external links.
- `pnpm test` runs Chromium against `dist/`. [Playwright](scripts/lib/browser.mjs) answers requests from disk and blocks other origins. No running server is needed. Tests cover the simulations, builder, search, copying, keyboard use, contrast, small screens, print and reading without JavaScript.

### Check the pictures

```sh
pnpm shoot / /handbook/rex-sessions/
pnpm shoot /handbook/rex-sessions/ --theme dark --device phone --at '#lingering-keeps-the-server-alive' --name lingering
pnpm shoot /handbook/approval/ --deep --full --theme light --device phone
```

Open the PNGs in `shots/`. The first command captures both themes at 1440 × 900 and 390 × 844. The second centers a section and saves a separate picture. The third opens deep dives and captures the entire page. Check captions and line wrapping. Try the controls by keyboard and inspect the page at 820 × 1180 in the browser too.

To change an illustration, edit [scripts/draw.mjs](scripts/draw.mjs) or its helpers in [scripts/lib/](scripts/lib/). Run `pnpm draw`, review the SVG changes in `src/assets/art/`, rebuild and take fresh pictures. The colors live in [src/styles/art.css](src/styles/art.css). The logos are separate.

## Check against Outpost

The handbook describes Outpost 0.1.0-dev at [`90d9968043796c8444865b84c83d46c8aecedc0a`](https://github.com/starbayhq/outpost/commit/90d9968043796c8444865b84c83d46c8aecedc0a). The `outpost` object in [src/data/handbook.ts](src/data/handbook.ts) controls the pin. Two development builds can have the same version and different behavior.

For a full check, install Git, tar and the Go version required by Outpost’s `go.mod` (currently Go 1.27.0 or later). Go may need to fetch its module dependencies on the first run.

```sh
pnpm source:sync
pnpm facts --check
```

[Source sync](scripts/sync-source.mjs) replaces **all of** `.source/` with a read-only snapshot in `.source/outpost/` and the revision in `.source/COMMIT`. It archives the exact commit, ignoring local edits.

- Sync reads the commit from the history of the checkout around `website/`. If a shallow clone doesn’t have it, sync fetches it from public GitHub.
- To use another public Outpost checkout, set `OUTPOST_REPO` to its path. Sync then stays local and stops if the commit is missing.
- The snapshot leaves out `website/`, so the handbook never quotes itself.

[The facts check](scripts/facts.mjs) runs [Go tests](scripts/facts/) on a simulated machine in a temporary copy. It compares the results with [src/data/outpost/](src/data/outpost/) without rewriting them. It checks the starter file and plans, then passes every combination of builder switches and every preset through Outpost’s TOML parser with four account names.

With the snapshot present, builds check citation paths and marked quotes, including those in figures. A different revision fails the build. Without the snapshot **or** Go, `pnpm facts --check` checks only the saved commit and version, then warns and skips regeneration and parser tests.

## When Outpost changes

1. Choose a commit that is already on GitHub, because every source link names it. A change to Outpost comes first, and the handbook follows in a later commit. Save the old commit ID. Review the changes between the two, including the tests and examples. In [src/data/handbook.ts](src/data/handbook.ts), set `outpost.commit` to the new full ID, `version` to `Version` in Outpost’s `internal/version/version.go` and `checked` to the review date in `YYYY-MM-DD` form.
2. Run `pnpm source:sync`. Check `.source/COMMIT`, the version and `.source/outpost/go.mod` before running the new code.
3. Run `pnpm facts`. This **replaces** `src/data/outpost/`. Review changes to `facts.json`, `plan.json`, `api.json` and `transcripts/`. If the schema or plan has changed, update the tests in `scripts/facts/`, the generator and `src/lib/settings.ts` as needed, then regenerate. Never patch the generated files by hand.
4. Run `pnpm check` and fix failures. Check the explanations in `src/data/findings.ts` and `src/data/report-fields.ts`. Update the old ID and version wherever they occur, including this guide, [the local walkthrough](src/content/chapters/try-it-locally.mdx) and [the installation guide](src/content/chapters/install-from-source.mdx).
5. Review changed behavior in the prose, commands, prompts, figures and homepage. Compare the scratch directory row in [Extend.astro](src/components/home/Extend.astro) with the example’s simulated plan below. It comes from a custom build, outside the generated stock transcripts.

   ```sh
   GOWORK=off go -C .source/outpost/examples/personal test -mod=readonly -count=1 -run '^TestCodingBox$/^dev$' -v .
   ```

6. Run [the site checks](#test-the-site) with the snapshot and Go present. Review the affected pages in both editions and ask a second reader to check the claims against the code. Keep the pin, generated data and text together in the same change.

Compare the two commits as well as the generated files. Look for changes a script can miss, such as a different order of steps, a default quoted in prose or a feature without a page.
