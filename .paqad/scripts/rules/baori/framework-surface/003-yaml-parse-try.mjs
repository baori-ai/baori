// @paqad-rule-script
// rule_id: RL-71a0
// source: docs/instructions/rules/baori/framework-surface.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "Looks only at the try block that lexically holds the yaml parse call: a parse in a helper that every caller wraps is still reported, and a catch is accepted when it mentions linePos, line or column."
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const strip = (text) => {
  let out = '';
  let i = 0;
  const n = text.length;
  const blank = (s) => s.replace(/[^\n]/g, ' ');
  while (i < n) {
    const c = text[i];
    const d = text[i + 1];
    if (c === '/' && d === '/') {
      let j = text.indexOf('\n', i);
      if (j === -1) j = n;
      out += blank(text.slice(i, j));
      i = j;
    } else if (c === '/' && d === '*') {
      let j = text.indexOf('*/', i + 2);
      j = j === -1 ? n : j + 2;
      out += blank(text.slice(i, j));
      i = j;
    } else if (c === "'" || c === '"' || c === '`') {
      let j = i + 1;
      let depth = 0;
      while (j < n) {
        if (text[j] === '\\') { j += 2; continue; }
        if (c === '`' && text[j] === '$' && text[j + 1] === '{') { depth++; j += 2; continue; }
        if (c === '`' && depth > 0 && text[j] === '}') { depth--; j++; continue; }
        if (depth === 0 && text[j] === c) break;
        if (c !== '`' && text[j] === '\n') break;
        j++;
      }
      j = Math.min(j + 1, n);
      out += c + blank(text.slice(i + 1, j - 1)) + (j - 1 > i ? text[j - 1] : '');
      i = j;
    } else {
      out += c;
      i++;
    }
  }
  return out;
};

const yamlParseCalls = (text, code) => {
  const direct = new Set();
  const spaces = new Set();
  for (const m of text.matchAll(/import\s+(?:([\w$]+)\s*,\s*)?\{([^}]*)\}\s*from\s*['"]yaml['"]/g)) {
    if (m[1]) spaces.add(m[1]);
    for (const part of m[2].split(',')) {
      const pm = /^\s*(?:type\s+)?(parse|parseDocument|parseAllDocuments)(?:\s+as\s+([\w$]+))?\s*$/.exec(part);
      if (pm && !/^\s*type\s/.test(part)) direct.add(pm[2] ?? pm[1]);
    }
  }
  for (const m of text.matchAll(/import\s+(?:\*\s*as\s+)?([\w$]+)\s+from\s*['"]yaml['"]/g)) spaces.add(m[1]);
  for (const m of text.matchAll(/(?:const|let|var)\s+([\w$]+)\s*=\s*require\(\s*['"]yaml['"]\s*\)/g)) spaces.add(m[1]);
  const names = [...direct].map((n) => n.replace(/\$/g, '\\$'));
  for (const s of spaces) names.push(`${s.replace(/\$/g, '\\$')}\\.(?:parse|parseDocument|parseAllDocuments)`);
  if (names.length === 0) return [];
  const call = new RegExp(`(?<![\\w$.])(?:${names.join('|')})\\s*\\(`, 'g');
  return [...code.matchAll(call)].map((m) => ({ index: m.index, open: m.index + m[0].length - 1 }));
};

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const SOURCE = /^packages\/[^/]+\/src\/.*\.(ts|mts|js|mjs)$/;
const SKIP = /^\.paqad\/scripts\/rules\/.*\/__fixtures__\/|\.(test|spec)\.[cm]?[jt]s$/;
const POSITION = /\blinePos\b|\.line\b|\bcolumn\b|\bcol\b/;

const blocks = (code) => {
  const stack = [];
  const tries = [];
  let lastTry = null;
  const wordBefore = (at) => {
    let j = at - 1;
    while (j >= 0 && /\s/.test(code[j])) j--;
    if (code[j] === ')') {
      let depth = 0;
      for (; j >= 0; j--) {
        if (code[j] === ')') depth++;
        else if (code[j] === '(' && --depth === 0) break;
      }
      j--;
      while (j >= 0 && /\s/.test(code[j])) j--;
    }
    let k = j;
    while (k >= 0 && /[\w$]/.test(code[k])) k--;
    return code.slice(k + 1, j + 1);
  };
  for (let i = 0; i < code.length; i++) {
    if (code[i] === '{') {
      const word = wordBefore(i);
      if (word === 'try') stack.push({ kind: 'try', start: i });
      else if (word === 'catch' && lastTry) stack.push({ kind: 'catch', start: i, owner: lastTry });
      else stack.push({ kind: 'other', start: i });
    } else if (code[i] === '}') {
      const top = stack.pop();
      if (!top) continue;
      if (top.kind === 'try') {
        lastTry = { start: top.start, end: i, catchStart: -1, catchEnd: -1 };
        tries.push(lastTry);
      } else if (top.kind === 'catch') {
        top.owner.catchStart = top.start;
        top.owner.catchEnd = i;
      }
    }
  }
  return tries;
};

for (const file of files) {
  if (!SOURCE.test(file) || SKIP.test(file)) continue;
  let text;
  try {
    text = readFileSync(join(projectRoot, file), 'utf8');
  } catch (error) {
    if (error.code === 'ENOENT') continue;
    process.stderr.write(`cannot read ${file}: ${error.message}\n`);
    process.exit(2);
  }
  const code = strip(text);
  const calls = yamlParseCalls(text, code);
  if (calls.length === 0) continue;
  const tries = blocks(code);
  for (const { index } of calls) {
    const line = code.slice(0, index).split('\n').length;
    const holding = tries.filter((t) => t.start < index && index < t.end).sort((a, b) => b.start - a.start)[0];
    if (!holding) {
      findings.push({ file, line, severity: 'high', message: `${file} parses yaml outside a try/catch. Wrap the parse in try/catch and throw a declaration error that names the file and the line and column of the parse error.` });
      continue;
    }
    const handler = holding.catchStart === -1 ? '' : text.slice(holding.catchStart, holding.catchEnd + 1);
    if (POSITION.test(handler)) continue;
    findings.push({ file, line, severity: 'high', message: `${file} catches a yaml parse error without its position. Report it as a declaration error that names the file and the line and column from the error's linePos.` });
  }
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-71a0', kind: 'deterministic', findings }));
