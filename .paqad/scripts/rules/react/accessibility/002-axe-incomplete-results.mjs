// @paqad-rule-script
// rule_id: RL-d85d
// source: docs/instructions/rules/react/accessibility.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "Reads packages/view/test/walk-support.ts and any other file under packages/view/test that calls axe.run. Such a file must read incomplete as code, such as results.incomplete or a destructured incomplete, outside comments and strings. A file that leaves nodes out of the incomplete results names them in a constant UNJUDGED_BY_AXE, which must be the one string 'svg.diagram', the diagram SVG whose contrast axe cannot judge. Whether the incomplete results then fail the test or are only reported is not judged, and a selector built elsewhere is not followed."
import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const TEST_DIR = /^packages\/view\/test\/.*\.[cm]?[jt]sx?$/;
const RUN = /\baxe\s*\.\s*run\s*\(/;
const UNJUDGED = /\bUNJUDGED_BY_AXE\b[^=\n]*=\s*(?:(['"`])((?:(?!\1).)*)\1|([^\n;]*))/;
const ONLY_UNJUDGED = 'svg.diagram';

for (const file of files) {
  if (!TEST_DIR.test(file)) continue;
  const text = read(file);
  if (text === null) continue;
  const { bare } = scan(text);
  const run = RUN.exec(bare);
  if (run && !/\bincomplete\b/.test(bare)) {
    findings.push({ file, line: lineOf(text, run.index), message: 'This axe helper reads only the violations from axe.run. Also read its incomplete results and fail or report on them.', severity: 'high' });
  }
  const left = UNJUDGED.exec(text);
  if (run && left && left[2] !== ONLY_UNJUDGED) {
    findings.push({ file, line: lineOf(text, left.index), message: `UNJUDGED_BY_AXE leaves out more than the diagram SVG. Only '${ONLY_UNJUDGED}' may be left out of the incomplete results, since axe cannot judge contrast inside it.`, severity: 'high' });
  }
}
report('RL-d85d');

function read(file) {
  const path = join(projectRoot, file);
  return existsSync(path) ? readFileSync(path, 'utf8') : null;
}

function scan(text) {
  let code = '';
  let bare = '';
  let prev = '';
  const n = text.length;
  const blank = (s) => s.replace(/[^\n]/g, ' ');
  let i = 0;
  while (i < n) {
    const c = text[i];
    const d = text[i + 1];
    if (c === '/' && (d === '/' || d === '*')) {
      let j = d === '/' ? text.indexOf('\n', i) : text.indexOf('*/', i + 2);
      j = j < 0 ? n : d === '/' ? j : j + 2;
      code += blank(text.slice(i, j));
      bare += blank(text.slice(i, j));
      i = j;
      continue;
    }
    if (c === '/' && /^$|[(,=:[!&|?{};+\-*%~^]/.test(prev)) {
      let k = i + 1;
      let inClass = false;
      while (k < n && text[k] !== '\n') {
        if (text[k] === '\\') k++;
        else if (text[k] === '[') inClass = true;
        else if (text[k] === ']') inClass = false;
        else if (text[k] === '/' && !inClass) break;
        k++;
      }
      if (k < n && text[k] === '/') {
        k++;
        while (k < n && /[a-z]/.test(text[k])) k++;
        code += text.slice(i, k);
        bare += blank(text.slice(i, k));
        prev = 'x';
        i = k;
        continue;
      }
    }
    if (c === '"' || c === "'" || c === '`') {
      let j = i + 1;
      while (j < n && text[j] !== c) {
        if (text[j] === '\\') j++;
        else if (c !== '`' && text[j] === '\n') break;
        j++;
      }
      j = Math.min(j + 1, n);
      const s = text.slice(i, j);
      code += s;
      bare += s.length > 1 ? c + blank(s.slice(1, -1)) + s.at(-1) : s;
      prev = 'x';
      i = j;
      continue;
    }
    code += c;
    bare += c;
    if (!/\s/.test(c)) prev = c;
    i++;
  }
  return { code, bare };
}

function lineOf(text, index) {
  return text.slice(0, index).split('\n').length;
}

function argsOf(bare, open) {
  const args = [];
  let depth = 0;
  let start = open + 1;
  let end = bare.length;
  for (let k = open; k < bare.length; k++) {
    const ch = bare[k];
    if (ch === '(' || ch === '[' || ch === '{') depth++;
    else if (ch === ')' || ch === ']' || ch === '}') {
      depth--;
      if (depth === 0) {
        args.push([start, k]);
        end = k;
        break;
      }
    } else if (ch === ',' && depth === 1) {
      args.push([start, k]);
      start = k + 1;
    }
  }
  return { end, args: args.filter(([a, b]) => bare.slice(a, b).trim() !== '') };
}

function report(ruleId) {
  process.stdout.write(JSON.stringify({ rule_id: ruleId, kind: 'deterministic', findings }));
}
