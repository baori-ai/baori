// @paqad-rule-script
// rule_id: RL-b084
// source: docs/instructions/rules/baori/typescript.md
// kind: deterministic
// scope: changed-files
// runtime: node
// false_positive_surface: "Judges coverage from the tsconfig files on disk, not from tsc itself; a pass of npm run typecheck is not checked here, and a hook that reaches tsc --noEmit through another npm script is not followed."
import { readFileSync } from 'node:fs';
import { join, posix } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];

function read(file) {
  try {
    return readFileSync(join(projectRoot, file), 'utf8');
  } catch (error) {
    if (error.code === 'ENOENT' || error.code === 'EISDIR') return null;
    process.stderr.write(`cannot read ${file}: ${error.message}\n`);
    process.exit(2);
  }
}

function lineOf(text, needle) {
  const idx = text.split('\n').findIndex((l) => l.includes(needle));
  return idx < 0 ? 1 : idx + 1;
}

function lenientJson(text) {
  let out = '';
  for (let i = 0; i < text.length; i++) {
    const ch = text[i];
    if (ch === '"') {
      let j = i + 1;
      while (j < text.length && text[j] !== '"') j += text[j] === '\\' ? 2 : 1;
      out += text.slice(i, j + 1);
      i = j;
    } else if (ch === '/' && text[i + 1] === '/') {
      while (i < text.length && text[i] !== '\n') i++;
      out += '\n';
    } else if (ch === '/' && text[i + 1] === '*') {
      const end = text.indexOf('*/', i + 2);
      out += text.slice(i, end < 0 ? text.length : end + 2).replace(/[^\n]/g, ' ');
      i = end < 0 ? text.length : end + 1;
    } else if (ch === ',' && /^\s*[}\]]/.test(text.slice(i + 1))) {
      out += ' ';
    } else {
      out += ch;
    }
  }
  return JSON.parse(out);
}

const TS = /\.(ts|tsx|mts|cts)$/;
const TEST_OR_SCRIPT = /\.test\.(ts|tsx|mts|cts)$|(^|\/)(test|tests|scripts)\//;
const SKIP = /(^|\/)(node_modules|dist)\/|^\.paqad\/scripts\/rules\/.*\/__fixtures__\/|^(\.paqad|\.claude|\.codex|\.idea|\.agents)\//;
const HOOK_FILES = ['lefthook.yml', 'lefthook.yaml', '.lefthook.yml', '.lefthook.yaml', 'package.json'];

function load(file) {
  const text = read(file);
  if (text === null) return null;
  try {
    return lenientJson(text);
  } catch {
    return null;
  }
}

function inherited(file, config, key, seen = new Set([file])) {
  if (config?.[key] !== undefined) return { base: posix.dirname(file), value: config[key] };
  const parents = Array.isArray(config?.extends) ? config.extends : [config?.extends];
  for (const parent of parents.slice().reverse()) {
    if (typeof parent !== 'string' || !parent.startsWith('.')) continue;
    const target = posix.normalize(posix.join(posix.dirname(file), parent.endsWith('.json') ? parent : `${parent}.json`));
    if (seen.has(target)) continue;
    seen.add(target);
    const found = inherited(target, load(target), key, seen);
    if (found) return found;
  }
  return null;
}

function globToRegex(glob) {
  let re = '';
  for (let i = 0; i < glob.length; i++) {
    const c = glob[i];
    if (c === '*' && glob[i + 1] === '*') {
      re += glob[i + 2] === '/' ? '(?:.*/)?' : '.*';
      i += glob[i + 2] === '/' ? 2 : 1;
    } else if (c === '*') re += '[^/]*';
    else if (c === '?') re += '[^/]';
    else re += c.replace(/[.+^${}()|[\]\\]/g, '\\$&');
  }
  return new RegExp(`^${re}$`);
}

function asPattern(entry) {
  const clean = entry.replace(/^\.\//, '').replace(/\/$/, '');
  const last = clean.split('/').pop();
  if (clean === '' || clean === '.') return '**/*';
  return /[*?]/.test(clean) || last.includes('.') ? clean : `${clean}/**/*`;
}

function matches(base, entries, file) {
  const rel = base === '.' ? file : posix.relative(base, file);
  if (rel.startsWith('..')) return false;
  return entries.some((entry) => typeof entry === 'string' && globToRegex(asPattern(entry)).test(rel));
}

function covers(file, config, target) {
  const listed = inherited(file, config, 'files');
  const include = inherited(file, config, 'include');
  const exclude = inherited(file, config, 'exclude');
  if (listed && listed.value.some((f) => posix.normalize(posix.join(listed.base, f)) === target)) return true;
  const scope = include ?? (listed ? null : { base: posix.dirname(file), value: ['**/*'] });
  if (!scope || !matches(scope.base, scope.value, target)) return false;
  const out = exclude ?? { base: posix.dirname(file), value: ['node_modules'] };
  return !matches(out.base, out.value, target);
}

function buildGraph() {
  const configs = [];
  const seen = new Set();
  const queue = ['tsconfig.json'];
  while (queue.length > 0) {
    const file = posix.normalize(queue.shift());
    if (seen.has(file)) continue;
    seen.add(file);
    const config = load(file);
    if (!config) continue;
    configs.push({ file, config });
    for (const ref of Array.isArray(config.references) ? config.references : []) {
      if (typeof ref?.path !== 'string') continue;
      const path = posix.join(posix.dirname(file), ref.path);
      queue.push(path.endsWith('.json') ? path : posix.join(path, 'tsconfig.json'));
    }
  }
  return configs;
}

function hookConfigs() {
  const configs = [];
  for (const hook of HOOK_FILES) {
    const text = read(hook);
    if (text === null) continue;
    for (const m of text.matchAll(/\btsc\b([^\n"'&|;]*)/g)) {
      if (!/--noEmit\b/.test(m[1])) continue;
      const project = /(?:-p|--project)\s+(\S+)/.exec(m[1]);
      let file = project ? posix.normalize(project[1]) : 'tsconfig.json';
      if (!file.endsWith('.json')) file = posix.join(file, 'tsconfig.json');
      const config = load(file);
      if (config) configs.push({ file, config });
    }
  }
  return configs;
}

const targets = files.filter((f) => TS.test(f) && !/\.d\.(ts|mts|cts)$/.test(f) && TEST_OR_SCRIPT.test(f) && !SKIP.test(f));
if (targets.length > 0) {
  const checked = [...buildGraph(), ...hookConfigs()];
  const reported = new Set();
  for (const file of targets) {
    if (checked.some(({ file: cfg, config }) => covers(cfg, config, file))) continue;
    const folder = posix.dirname(file);
    if (reported.has(folder)) continue;
    reported.add(folder);
    findings.push({
      file,
      line: 1,
      severity: 'high',
      message: `${folder} holds TypeScript tests or scripts that neither tsc -b nor a tsc --noEmit hook type checks. Add the folder to the include of a tsconfig referenced from the root tsconfig.json, or run tsc --noEmit -p on a config that includes it from a git hook.`,
    });
  }
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-b084', kind: 'deterministic', findings }));
