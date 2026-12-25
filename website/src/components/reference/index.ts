import Command from './Command.astro';
import Settings from './Settings.astro';
import Refusals from './Refusals.astro';
import ExitCodes from './ExitCodes.astro';
import Tools from './Tools.astro';
import Packages from './Packages.astro';
import GoApi from './GoApi.astro';
import Fields from './Fields.astro';
import Findings from './Findings.astro';
import ConfigBuilder from '../builder/ConfigBuilder.astro';

/** Tables and lists that come straight from src/data/outpost/, which `pnpm facts` generates. */
export const reference = { Command, Settings, Refusals, ExitCodes, Tools, Packages, GoApi, Fields, Findings, ConfigBuilder };
