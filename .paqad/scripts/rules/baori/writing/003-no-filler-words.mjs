// @paqad-rule-script
// rule_id: RL-323a
// source: docs/instructions/rules/baori/writing.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "One of the words used in its literal sense in a doc or message; a word quoted as a mention is already skipped."
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const WORD = /\b(simply|just|easy|obviously)\b/gi;
const SKIP_FILE = /(^|\/)(node_modules|dist|\.git)\/|^\.paqad\/scripts\/rules\/.*\/__fixtures__\//;
const OWNED = /^(\.paqad|\.claude|\.codex|\.idea)\/|^(AGENTS|CLAUDE)\.md$|^docs\/instructions\/rules\/(_shared|coding|content|security)\/|^docs\/instructions\/rules\/(rule-script-map|module-map)\.yml$|^docs\/instructions\/workflows\//;
const RULES_DIR = /^docs\/instructions\/rules\//;
const TS_SRC = /^packages\/[^/]+\/src\/.+\.ts$/;
const GO_SRC = /^runtime\/.+\.go$/;

// Markdown prose of one line, same length: inline code, link targets and URLs blanked so columns stay true.
const blank = (s) => ' '.repeat(s.length);
const mdProse = (line) => line.replace(/`[^`]*`/g, blank).replace(/\]\([^)]*\)/g, blank).replace(/https?:\/\/\S+/g, blank);

// String literal contents of a source file, per line and column-aligned; comments are dropped.
// Backtick strings and block comments may span lines.
function literals(lines) {
  let quote = null; let block = false;
  return lines.map((line) => {
    const out = Array.from(line, () => ' ');
    for (let j = 0; j < line.length; j++) {
      const c = line[j];
      if (block) { if (c === '*' && line[j + 1] === '/') { block = false; j++; } continue; }
      if (quote) {
        if (c === '\\') { j++; continue; }
        if (c === quote) { quote = null; continue; }
        out[j] = c; continue;
      }
      if (c === '/' && line[j + 1] === '/') break;
      if (c === '/' && line[j + 1] === '*') { block = true; j++; continue; }
      if (c === '"' || c === "'" || c === '`') quote = c;
    }
    if (quote && quote !== '`') quote = null;
    return out.join('');
  });
}

function scan(file, texts, where) {
  texts.forEach((text, i) => {
    for (const m of text.matchAll(WORD)) {
      const before = text[m.index - 1]; const after = text[m.index + m[0].length];
      if (before && after && /["'“‘]/.test(before) && /["'”’]/.test(after)) continue;
      findings.push({
        file,
        line: i + 1,
        message: `Filler word at column ${m.index + 1} in ${where}; the writing rule bans it. Fix: delete it, or replace it with the concrete step or reason.`,
        severity: 'high',
      });
    }
  });
}

for (const file of files) {
  if (SKIP_FILE.test(file) || OWNED.test(file)) continue;
  const isReadme = /(^|\/)README\.md$/.test(file);
  const isDoc = file.endsWith('.md') && (isReadme || !RULES_DIR.test(file));
  if (!isDoc && !TS_SRC.test(file) && !GO_SRC.test(file)) continue;
  let text;
  try { text = readFileSync(join(projectRoot, file), 'utf8'); } catch (error) { if (error.code === 'ENOENT') continue; process.stderr.write(`cannot read ${file}: ${error.message}\n`); process.exit(2); }
  const lines = text.split('\n');
  if (isDoc) {
    let fence = null;
    scan(file, lines.map((line) => {
      const f = /^\s*(```|~~~)/.exec(line);
      if (f) { if (!fence) fence = f[1]; else if (line.trim().startsWith(fence)) fence = null; return ''; }
      return fence ? '' : mdProse(line);
    }), 'a doc');
  } else {
    scan(file, literals(lines), 'a message string');
  }
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-323a', kind: 'deterministic', findings }));
