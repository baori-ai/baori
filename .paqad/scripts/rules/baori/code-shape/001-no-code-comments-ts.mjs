// @paqad-rule-script
// rule_id: RL-7b98
// source: docs/instructions/rules/baori/code-shape.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
import { readFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const TS_FILE = /\.(ts|mts|cts|tsx|mjs|cjs|js|jsx)$/;
const SKIP = new RegExp(
  '(^|/)(node_modules|dist)/|^\\.paqad/scripts/rules/.*/__fixtures__/|^(\\.paqad|\\.claude|\\.codex|\\.idea)/' +
    '|^docs/instructions/(rules/(_shared|coding|content|security)|workflows)/|^packages/contract/src/types\\.ts$',
);
const DIRECTIVE = /^(\/\/|\/\*+)\s*(@ts-expect-error|@ts-check|@ts-nocheck|eslint-|prettier-ignore|(c8|istanbul|v8) ignore|[#@]__PURE__|@__NO_SIDE_EFFECTS__)|^\/\/\/\s*<reference|^#!/;
const HEADER = /^(#![^\n]*\n)?\s*(\/\*[^]*?\*\/|(\/\/[^\n]*\n?)+)/;
const isGenerated = (text) => {
  const head = HEADER.exec(text.slice(0, 600))?.[0] ?? '';
  return /generated/i.test(head) && /do not edit/i.test(head);
};
const CODE = [
  /\{\s*$/,
  /^\}/,
  /^(import|export)\s.*\bfrom\s+['"]/,
  /^(export\s+)?(const|let|var)\s+[\w${}[\],\s]+(:[^=]+)?=[^=]/,
  /^(export\s+)?(async\s+)?function\s*\*?\s*[\w$]+\s*[(<]/,
  /^[\w$]+(\.[\w$]+)*\([^)]*\)$/,
];
const MESSAGES = {
  body: 'Comment inside a function body. Fix: delete it and put the reason in the module doc under docs/modules/.',
  trailing: 'Comment at the end of a line of code. Fix: delete it, or move it onto its own line above the declaration as a doc comment.',
  dead: 'Commented-out code. Fix: delete it; git history keeps the old version.',
};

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

function scan(source, text) {
  const comments = new Map();
  const bodies = [];
  const visit = (node) => {
    if (isJsDoc(node)) return;
    for (const r of ts.getLeadingCommentRanges(text, node.pos) ?? []) comments.set(r.pos, r);
    for (const r of ts.getTrailingCommentRanges(text, node.end) ?? []) comments.set(r.pos, r);
    if (ts.isArrowFunction(node)) bodies.push([node.equalsGreaterThanToken.end, node.end]);
    else if ((ts.isFunctionLike(node) || ts.isClassStaticBlockDeclaration(node)) && node.body) {
      bodies.push([node.body.getStart(source), node.body.end]);
    }
    for (const child of node.getChildren(source)) visit(child);
  };
  visit(source);
  return { comments: [...comments.values()].sort((a, b) => a.pos - b.pos), bodies };
}

function toComment(source, text, range, bodies) {
  const raw = text.slice(range.pos, range.end);
  const lineStart = text.lastIndexOf('\n', range.pos - 1) + 1;
  return {
    raw,
    line: source.getLineAndCharacterOfPosition(range.pos).line + 1,
    inBody: bodies.some(([start, end]) => range.pos > start && range.pos < end),
    trailing: text.slice(lineStart, range.pos).trim() !== '',
  };
}

function report(file, comments) {
  const last = {};
  let group = [];
  const push = (kind, line) => {
    const joined = last[kind] !== undefined && line === last[kind] + 1;
    last[kind] = line;
    if (!joined) findings.push({ file, line, message: MESSAGES[kind], severity: 'high' });
  };
  const flush = () => {
    const lines = group.map((c) => c.raw.slice(2));
    const code = lines.filter((l) => /^ ?\S/.test(l) && CODE.some((re) => re.test(l.trim()))).length;
    const blank = lines.filter((l) => l.trim() === '').length;
    if (code > 0 && code + blank === lines.length) push('dead', group[0].line);
    group = [];
  };
  for (const c of comments) {
    if (DIRECTIVE.test(c.raw)) continue;
    const candidate = !c.inBody && !c.trailing && c.raw.startsWith('//');
    if (!candidate || (group.length > 0 && c.line !== group.at(-1).line + 1)) flush();
    if (candidate) group.push(c);
    else if (c.inBody) push('body', c.line);
    else if (c.trailing) push('trailing', c.line);
  }
  flush();
}

for (const file of files) {
  if (!TS_FILE.test(file) || SKIP.test(file)) continue;
  let text;
  try {
    text = readFileSync(join(projectRoot, file), 'utf8');
  } catch (error) {
    if (error.code === 'ENOENT') continue;
    process.stderr.write(`cannot read ${file}: ${error.message}\n`);
    process.exit(2);
  }
  if (isGenerated(text)) continue;
  const source = ts.createSourceFile(file, text, ts.ScriptTarget.Latest, true);
  if (source.parseDiagnostics.length > 0) {
    findings.push({ file, line: 1, severity: 'high', message: `${file} does not parse, so this rule cannot read it. Fix: correct the syntax.` });
    continue;
  }
  const { comments, bodies } = scan(source, text);
  report(file, comments.map((range) => toComment(source, text, range, bodies)));
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-7b98', kind: 'deterministic', findings }));
