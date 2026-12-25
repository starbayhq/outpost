// @ts-check
/**
 * Compare an example with the help text of the program it calls.
 * @typedef {{ help: Record<string, string>, tools: { name: string }[], version: string }} Facts
 * @param {string} line
 * @param {Facts} facts
 * @param {boolean} [sentence] In a sentence, a command may stand for itself, without its arguments.
 * @returns {{ error?: string, changes?: boolean } | undefined}
 */
export function commandProblem(line, facts, sentence = false) {
  // Only where a command can stand, so that `go build -o ./starbay-outpost` isn't one.
  const calls = /(?:^|[;|&(]|\bssh \S+ ['"]?)\s*(?:(?:if|then|sudo)\s+)*(?:\.\/|\/usr\/local\/(?:s?bin)\/)?starbay-outpost(?=\s|$)([^|;&<>#)]*)/g;
  let changes = /^\s*(?:sudo )?(?:ufw (?!status\b|show\b)|systemctl (?:-\S+ )*(?!-|status|is-|show|list|cat)|apt(?:-get)? (?!list|-s)|loginctl enable-|reboot|adduser|usermod|rm |\.\/install\.sh(?! --dry-run))/.test(line);
  let found = false;
  for (const [, args] of line.matchAll(calls)) {
    found = true;
    const words = args.match(/"[^"]*"|'[^']*'|\S+/g) ?? [];
    const result = checkArgs(words.map(word => word.replace(/^['"]|['"]$/g, '')), facts, sentence);
    if (result.error) return result;
    changes ||= !!result.changes;
  }
  return found || changes ? { changes } : undefined;
}

/** @param {string[]} words @param {Facts} facts @param {boolean} sentence
 * @returns {{ error?: string, changes?: boolean }} */
function checkArgs(words, facts, sentence) {
  const options = [], names = [];
  for (let i = 0; i < words.length; i++) {
    const word = words[i];
    if (!word.startsWith('-')) { names.push(word); continue; }
    const option = word.split('=')[0];
    if (['--config', '--developer', '--expect-plan'].includes(option)) {
      const value = word.includes('=') ? word.slice(option.length + 1) : words[++i];
      if (!value || value.startsWith('-')) return { error: option + ' needs a value.' };
    } else if (word.includes('=')) return { error: word + ' is not a valid option.' };
    options.push(option);
  }
  const [command, operand] = names;
  if (!command) {
    const bad = options.find(option => !['-h', '--help', '--no-color'].includes(option));
    return bad ? { error: `starbay-outpost has no option ${bad} without a command.` } : {};
  }
  if (!Object.hasOwn(facts.help, command)) return { error: `Outpost ${facts.version} has no command “${command}”.` };
  // Descriptions mention other commands' options, e.g. apply explains plan --json.
  const [usage, shared] = facts.help[command].split('\nShared options\n');
  const valid = new Set((usage.split('\n')[0] + '\n' + shared).match(/(?<![\w-])--?[a-z][a-z-]*/g));
  if (valid.has('-i')) valid.add('--interactive');
  for (const option of options) {
    if (!valid.has(option)) return { error: `“${command}” has no option ${option}.` };
  }
  if (command === 'upgrade' && operand && /^[a-z]/.test(operand) && !facts.tools.some(tool => tool.name === operand)) return { error: `upgrade doesn’t know the tool “${operand}”.` };
  if (options.includes('--compact') && options.includes('--json')) return { error: '--compact and --json exclude each other.' };
  if (options.some(o => ['-i', '--interactive'].includes(o)) && options.some(o => ['--compact', '--json'].includes(o))) return { error: 'Interactive status excludes --compact and --json.' };
  if (options.includes('--expect-plan') && !options.includes('--yes')) return { error: '--expect-plan needs --yes.' };
  if (options.some(o => o === '-h' || o === '--help')) return {};
  if (!sentence && command === 'upgrade' && !operand) return { error: 'upgrade needs the name of a tool.' };
  if (options.includes('--files-only') && options.includes('--yes') && !options.includes('--expect-plan')) return { error: 'With --files-only, --yes needs --expect-plan.' };
  const changes = command === 'apply' || command === 'run' || command === 'secret' || command === 'init' && !options.includes('--print') || command === 'upgrade' && options.includes('--yes');
  return { changes };
}
