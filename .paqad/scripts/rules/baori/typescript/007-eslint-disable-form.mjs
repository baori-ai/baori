// @paqad-rule-script
// rule_id: RL-6298
// source: docs/instructions/rules/baori/typescript.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
import { readFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const CODE_FILE = /\.(ts|mts|cts|tsx|js|mjs|cjs|jsx)$/;
const DIRECTIVE = /^\s*eslint-disable(-next-line|-line)?(?=\s|$)([\s\S]*)$/;
const SKIP = new RegExp(
  '(^|/)(node_modules|dist)/|^\\.paqad/scripts/rules/.*/__fixtures__/|^(\\.paqad|\\.claude|\\.codex|\\.idea)/' +
    '|^docs/instructions/(rules/(_shared|coding|content|security)|workflows)/',
);
const FORM = 'eslint-disable-next-line <rule> -- <reason>';

function loadTs(root) {
  for (const base of [join(root, 'package.json'), import.meta.url]) {
    try {
      return createRequire(base)('typescript');
    } catch {}
  }
  return null;
}

const ts = loadTs(projectRoot);
if (!ts) {
  process.stderr.write('typescript cannot be loaded, so this rule cannot judge any file. Fix: run npm install.\n');
  process.exit(2);
}
const isJsDoc = (node) => node.kind >= ts.SyntaxKind.FirstJSDocNode && node.kind <= ts.SyntaxKind.LastJSDocNode;

function comments(source, text) {
  const seen = new Map();
  const visit = (node) => {
    if (isJsDoc(node)) return;
    for (const r of ts.getLeadingCommentRanges(text, node.pos) ?? []) seen.set(r.pos, r);
    for (const r of ts.getTrailingCommentRanges(text, node.end) ?? []) seen.set(r.pos, r);
    for (const child of node.getChildren(source)) visit(child);
  };
  visit(source);
  return [...seen.values()].sort((a, b) => a.pos - b.pos);
}

function problems(kind, rest, count) {
  const out = [];
  const cut = rest.search(/\s-{2,}\s/);
  const rules = (cut < 0 ? rest : rest.slice(0, cut)).trim();
  const reason = cut < 0 ? '' : rest.slice(cut).replace(/^\s-{2,}\s/, '').trim();
  if (kind === undefined) {
    out.push(`eslint-disable without -next-line turns the rule off for the rest of the file or block. Fix: replace it with one ${FORM} above the line that needs it.`);
  } else if (kind === '-line') {
    out.push(`eslint-disable-line is used; only the next-line form is allowed. Fix: move it to its own line above the code as ${FORM}.`);
  }
  if (rules === '') out.push(`eslint-disable names no rule. Fix: name the one rule it turns off, as in ${FORM}.`);
  if (reason === '') out.push(`eslint-disable gives no reason after --. Fix: add " -- <why this line breaks the rule>" after the rule name.`);
  if (count > 1) out.push(`A second eslint-disable in this file; a file holds at most one. Fix: change the code so the rule passes, or keep a single ${FORM}.`);
  return out;
}

for (const file of files) {
  if (!CODE_FILE.test(file) || SKIP.test(file)) continue;
  let text;
  try {
    text = readFileSync(join(projectRoot, file), 'utf8');
  } catch (error) {
    if (error.code === 'ENOENT') continue;
    process.stderr.write(`cannot read ${file}: ${error.message}\n`);
    process.exit(2);
  }
  const source = ts.createSourceFile(file, text, ts.ScriptTarget.Latest, true);
  if (source.parseDiagnostics.length > 0) {
    findings.push({ file, line: 1, severity: 'high', message: `${file} does not parse, so this rule cannot read it. Fix: correct the syntax.` });
    continue;
  }
  let count = 0;
  for (const range of comments(source, text)) {
    const raw = text.slice(range.pos, range.end);
    const body = raw.startsWith('//') ? raw.slice(2) : raw.slice(2, -2);
    const match = DIRECTIVE.exec(body);
    if (!match) continue;
    count += 1;
    const line = source.getLineAndCharacterOfPosition(range.pos).line + 1;
    for (const message of problems(match[1], match[2], count)) {
      findings.push({ file, line, message, severity: 'high' });
    }
  }
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-6298', kind: 'deterministic', findings }));
