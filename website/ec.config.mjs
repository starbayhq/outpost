// @ts-check
import { defineEcConfig, definePlugin, ExpressiveCodeTheme } from 'astro-expressive-code';
import { sourceUrl } from './src/lib/verify.ts';
import { places } from './src/data/prompts.ts';
import { checkExcerpt, location } from './scripts/lib/excerpts.mjs';

const excerpts = definePlugin({
  name: 'Pinned source excerpts',
  baseStyles: `
    .code-source { padding-block-start: 0.4rem; font: 400 var(--text-detail)/1.5 var(--interface); }
    .code-source a { color: var(--starbay-secondary); text-decoration: none; }
    .code-source a:hover { color: var(--starbay-sea); text-decoration: underline; }
  `,
  hooks: {
    preprocessMetadata({ codeBlock }) {
      const { metaOptions, parentDocument } = codeBlock;
      checkExcerpt(metaOptions, codeBlock.code, location(parentDocument?.sourceFilePath));
    },
    postprocessRenderedBlockGroup({ renderData, renderedGroupContents }) {
      for (const { codeBlock } of renderedGroupContents) {
        const file = codeBlock.metaOptions.getString('title');
        if (!file || !codeBlock.metaOptions.getBoolean('source')) continue;
        renderData.groupAst.children.push({
          type: 'element', tagName: 'div', properties: { className: ['code-source'] },
          children: [{
            type: 'element', tagName: 'a', properties: { href: sourceUrl({ file }) },
            children: [{ type: 'text', value: 'View this file on GitHub ↗' }]
          }]
        });
      }
    }
  }
});

/**
 * Say where a command belongs, and whether it changes that machine:
 *
 *     ```bash where="root" changes
 */
const whereabouts = definePlugin({
  name: 'Where to type it',
  hooks: {
    preprocessMetadata({ codeBlock }) {
      const where = codeBlock.metaOptions.getString('where');
      if (!where) return;
      const place = places[/** @type {import('./src/data/prompts.ts').Where} */ (where)];
      if (!place) throw new Error(`${location(codeBlock.parentDocument?.sourceFilePath)}: where="${where}" is not one of ${Object.keys(places).join(', ')}.`);
      /** @type {{ title?: string }} */ (codeBlock.props).title = place;
    },
    postprocessRenderedBlock({ codeBlock, renderData }) {
      const where = codeBlock.metaOptions.getString('where');
      if (!where) return;
      const frame = renderData.blockAst;
      frame.properties.dataWhere = where;
      if (!codeBlock.metaOptions.getBoolean('changes')) return;
      frame.properties.dataChanges = '';
      const caption = frame.children.find(node => node.type === 'element' && node.tagName === 'figcaption');
      if (caption?.type === 'element') caption.children.push({
        type: 'element', tagName: 'span', properties: { className: ['change'] },
        children: [{ type: 'text', value: 'Changes the server' }]
      });
    }
  }
});

/**
 * The code colors of the Starbay palette, for Starship Dawn and Starship Day.
 * @param {string} name @param {'dark' | 'light'} type @param {Record<string, string>} color
 */
const theme = (name, type, color) => new ExpressiveCodeTheme({
  name, type,
  colors: { 'editor.background': color.surface, 'editor.foreground': color.text },
  tokenColors: [
    { scope: ['comment', 'punctuation.definition.comment'], settings: { foreground: color.secondary } },
    { scope: ['string', 'markup.inline.raw', 'punctuation.definition.string'], settings: { foreground: color.green } },
    { scope: ['constant', 'constant.numeric', 'constant.language', 'support.constant', 'variable.other.constant'], settings: { foreground: color.accent } },
    { scope: ['entity.name.function', 'support.function', 'meta.function-call entity.name.function', 'entity.name.section'], settings: { foreground: color.blue } },
    { scope: ['variable.parameter', 'entity.name.type', 'support.type', 'entity.other.attribute-name', 'support.type.property-name'], settings: { foreground: color.sea } },
    { scope: ['keyword', 'storage', 'keyword.control', 'keyword.operator.new', 'keyword.operator.expression', 'entity.name.tag'], settings: { foreground: color.magenta } },
    { scope: ['keyword.operator', 'punctuation', 'meta.brace', 'storage.type.function.arrow'], settings: { foreground: color.text } },
    { scope: ['markup.inserted'], settings: { foreground: color.green } },
    { scope: ['markup.deleted', 'invalid'], settings: { foreground: color.red } }
  ]
});

export default defineEcConfig({
  themes: [
    theme('starship-day', 'light', {
      surface: '#f8f0de', text: '#1e282b', secondary: '#50645e', accent: '#a4420a', green: '#4d6a27',
      blue: '#316397', sea: '#166c60', magenta: '#984277', red: '#af3433'
    }),
    theme('starship-dawn', 'dark', {
      surface: '#172023', text: '#e2dac1', secondary: '#8ea399', accent: '#ffab73', green: '#a7c489',
      blue: '#8fb4df', sea: '#80c1b2', magenta: '#f2b9d7', red: '#fb948e'
    })
  ],
  // Follow the device, and the reader's own choice when there is one.
  useDarkModeMediaQuery: true,
  themeCssSelector: theme => `[data-theme='${theme.type}']`,
  minSyntaxHighlightingColorContrast: 4.5,
  defaultProps: { wrap: true },
  styleOverrides: {
    borderColor: 'var(--starbay-border)',
    borderRadius: 'var(--corner)',
    codeFontFamily: 'var(--code)',
    codeFontSize: '0.875rem',
    codeLineHeight: '1.65',
    codePaddingInline: '1rem',
    codePaddingBlock: '0.75rem',
    uiFontFamily: 'var(--interface)',
    uiFontSize: 'var(--text-detail)',
    focusBorder: 'var(--starbay-accent)',
    frames: {
      frameBoxShadowCssValue: 'none',
      editorTabBarBackground: 'var(--starbay-surface)',
      editorTabBarBorderColor: 'var(--starbay-border)',
      editorTabBarBorderBottomColor: 'var(--starbay-border)',
      editorActiveTabBackground: 'transparent',
      editorActiveTabForeground: 'var(--starbay-secondary)',
      editorActiveTabBorderColor: 'transparent',
      editorActiveTabIndicatorTopColor: 'transparent',
      editorActiveTabIndicatorBottomColor: 'transparent',
      editorBackground: 'var(--starbay-surface)',
      terminalTitlebarBackground: 'var(--starbay-surface)',
      terminalTitlebarForeground: 'var(--starbay-secondary)',
      terminalTitlebarBorderBottomColor: 'var(--starbay-border)',
      terminalTitlebarDotsForeground: 'transparent',
      terminalBackground: 'var(--starbay-surface)',
      inlineButtonForeground: 'var(--starbay-secondary)',
      inlineButtonBackground: 'transparent',
      inlineButtonBorder: 'transparent',
      tooltipSuccessBackground: 'var(--starbay-heading)',
      tooltipSuccessForeground: 'var(--starbay-background)'
    }
  },
  plugins: [excerpts, whereabouts]
});
