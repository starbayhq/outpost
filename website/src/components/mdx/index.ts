import { interactive } from '../interactive';
import Lede from './Lede.astro';
import Learn from './Learn.astro';
import Before from './Before.astro';
import Access from './Access.astro';
import Steps from './Steps.astro';
import Check from './Check.astro';
import Callout from './Callout.astro';
import DeepDive from './DeepDive.astro';
import Aside from './Aside.astro';
import Figure from './Figure.astro';
import Source from './Source.astro';
import Term from './Term.astro';
import Layer from './Layer.astro';
import Kbd from './Kbd.astro';
import Recap from './Recap.astro';
import Table from './Table.astro';
import Transcript from './Transcript.astro';
import Prompt from './Prompt.astro';
import { reference } from '../reference';

/** Everything a chapter can use without an import. */
export const components = {
  Lede, Learn, Before, Access, Steps, Check, Callout, DeepDive, Aside, Figure, Source, Term, Layer, Kbd, Recap,
  table: Table, Transcript, Prompt, ...interactive, ...reference
};
