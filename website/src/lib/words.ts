import ts from 'typescript';

const word = /[\p{L}\p{N}]+(?:[’'-][\p{L}\p{N}]+)*/gu;
const mask = (text: string) => text.replace(/[^\r\n]/g, ' ');

function parse(code: string) {
  return ts.createSourceFile('data.tsx', code, ts.ScriptTarget.Latest, false, ts.ScriptKind.TSX) as ts.SourceFile & { parseDiagnostics: readonly ts.Diagnostic[] };
}

// MDX separates top-level JavaScript from prose with a blank line. A blank
// line inside an object, function or template isn't the end of the statement.
function moduleEnd(source: string, start: number) {
  const boundary = /\r?\n[ \t]*\r?\n/g;
  boundary.lastIndex = start;
  let match;
  while ((match = boundary.exec(source))) {
    if (!parse(source.slice(start, match.index)).parseDiagnostics.length) return match.index;
  }
  return source.length;
}

function openingTagEnd(source: string, start: number) {
  function endOfOpening(node: ts.Node): number | undefined {
    if (node.pos !== 0) return;
    if (ts.isJsxOpeningElement(node) || ts.isJsxSelfClosingElement(node)) return node.end;
    return ts.forEachChild(node, endOfOpening);
  }
  const end = endOfOpening(parse(source.slice(start)));
  return end === undefined ? undefined : start + end;
}

/** Remove MDX data while preserving line positions and the component boundaries. */
export function maskMdxData(source: string) {
  // Only tags with expressions need the TSX parser. A quoted prop can contain ">".
  const literalTagEnd = /(?:\s+[\w-]+(?:\s*=\s*(?:"[^"]*"|'[^']*'))?)*\s*\/?>/y;
  const syntax = /^(?:export|import)\s+|<([A-Za-z][\w.-]*)(?=[\s/>])|(`+)[^\n]*?\2/gm;
  let result = '';
  let cursor = 0;
  for (let match; (match = syntax.exec(source));) {
    const start = match.index;
    let end = syntax.lastIndex;
    let replacement: string;
    if (match[1]) {
      literalTagEnd.lastIndex = end;
      const tagEnd = literalTagEnd.test(source) ? literalTagEnd.lastIndex : openingTagEnd(source, start);
      if (!tagEnd || source[tagEnd - 1] !== '>') continue;
      const close = source[tagEnd - 2] === '/' ? tagEnd - 2 : tagEnd - 1;
      replacement = source.slice(start, end) + mask(source.slice(end, close)) + source.slice(close, tagEnd);
      end = tagEnd;
    } else {
      if (!match[2]) end = moduleEnd(source, start);
      replacement = mask(source.slice(start, end));
    }
    result += source.slice(cursor, start) + replacement;
    cursor = syntax.lastIndex = end;
  }
  return result + source.slice(cursor);
}

export function prose(source: string) {
  return maskMdxData(source
    .replace(/^---\r?\n[\s\S]*?\r?\n---(?:\r?\n|$)/, '')
    .replace(/^[ \t]*(`{3,}|~{3,})[^\n]*\n[\s\S]*?^[ \t]*\1[ \t]*$/gm, '')
    .replace(/\{\/\*[\s\S]*?\*\/\}|<!--[\s\S]*?-->/g, mask))
    .replace(/<\/?[A-Za-z][\w.-]*[\s/]*>/g, mask)
    .replace(/\]\([^\n)]+\)/g, mask);
}

export const wordCount = (source: string) => prose(source).match(word)?.length ?? 0;
export const readingTime = (source: string) => Math.max(1, Math.ceil(wordCount(source) / 220));
