import { outpost } from './handbook.ts';

/** Names, descriptions and addresses that more than one page uses. */
export const site = {
  name: 'Starbay Outpost',
  title: 'Starbay Outpost · Your server. Always on.',
  description:
    'Outpost sets up and maintains your own development server. Your agent prepares a plan, you approve it, and your shell keeps running when you close the laptop.',
  preview: {
    path: '/social-preview.png',
    alt: 'Starbay Outpost. Your server. Always on. Beside the words, a satellite with two solar panels above the sunlit horizon.'
  },
  maker: { name: 'Arpit Jalan', website: 'https://www.arpitjalan.com/', github: 'https://github.com/arpitjalan', x: '@arpitjalan' }
} as const;

/**
 * Starbay and its projects. Every page that names one of them links to these addresses.
 */
export const starbay = {
  name: 'Starbay',
  url: 'https://www.starbayhq.com',
  what: 'The home of all four',
  tagline: 'Build your starship. Call it home.',
  /** In the order of Starbay’s homepage. */
  projects: [
    { name: 'Pilot', url: 'https://pilot.starbayhq.com', what: 'Your AI agent' },
    { name: 'Outpost', url: 'https://outpost.starbayhq.com', what: 'Your always-on server' },
    { name: 'Logbook', url: 'https://logbook.starbayhq.com', what: 'Your notebook' },
    { name: 'Deck', url: 'https://deck.starbayhq.com', what: 'Your Linux workstation' }
  ]
} as const;

/** The projects next to Outpost that a reader needs. None of them is part of Outpost. */
export const upstream = {
  rex: 'https://www.superlogical.com/rex',
  rexDocs: 'https://www.superlogical.com/rex/docs/',
  rexRemote: 'https://www.superlogical.com/rex/docs/linux/remote-access',
  rexTerms: 'https://www.superlogical.com/terms',
  littleArms: 'https://github.com/ryanrhughes/little-arms'
} as const;

/** A file in Outpost's repository, at the revision this site was checked against. */
export const inOutpost = (path = '') => `${outpost.repo}/${path && !path.endsWith('/') ? 'blob' : 'tree'}/${outpost.commit}/${path}`;
