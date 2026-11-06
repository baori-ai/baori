// @paqad-rule-script
// rule_id: RL-80f5
// source: docs/instructions/rules/react/state.md
// kind: deterministic
// scope: changed-files
// runtime: node
// false_positive_surface: "Reads calls by name, so a renamed alias such as const f = fetch is not seen. Words in a string are not flagged."
import { readFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const ts = loadTypescript(projectRoot);
if (!ts) {
  process.stderr.write('typescript cannot be loaded\n');
  process.exit(2);
}
const IN_SCOPE = /^packages\/view\/src\/.*\.(ts|tsx|js|jsx|mjs)$/;
const DATA = /^packages\/view\/src\/data\//;
const GLOBALS = new Set(['window', 'globalThis', 'self']);
const CONNECTIONS = new Set(['EventSource', 'WebSocket']);
const lineAt = (source, node) => source.getLineAndCharacterOfPosition(node.getStart(source)).line + 1;

function nameOf(expression) {
  if (ts.isIdentifier(expression)) return expression.text;
  const global = ts.isPropertyAccessExpression(expression) && ts.isIdentifier(expression.expression);
  return global && GLOBALS.has(expression.expression.text) ? expression.name.text : null;
}

function reached(node) {
  if (ts.isCallExpression(node) && nameOf(node.expression) === 'fetch') return 'fetch';
  if (ts.isNewExpression(node) && CONNECTIONS.has(nameOf(node.expression))) return nameOf(node.expression);
  return null;
}

for (const file of files) {
  if (!IN_SCOPE.test(file) || DATA.test(file)) continue;
  const source = parsed(ts, file, readFileSync(join(projectRoot, file), 'utf8'));
  const visit = (node) => {
    const what = reached(node);
    if (what) {
      findings.push({
        file,
        line: lineAt(source, node),
        message: `${what} outside src/data/. Fix: move it to the module under packages/view/src/data/ and render its state.`,
        severity: 'high',
      });
    }
    ts.forEachChild(node, visit);
  };
  visit(source);
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-80f5', kind: 'deterministic', findings }));

function loadTypescript(root) {
  for (const base of [join(root, 'noop.js'), import.meta.url]) {
    try {
      return createRequire(base)('typescript');
    } catch {}
  }
  return null;
}

function parsed(ts, file, text) {
  const kind = file.endsWith('x') ? ts.ScriptKind.TSX : ts.ScriptKind.TS;
  const source = ts.createSourceFile(file, text, ts.ScriptTarget.Latest, true, kind);
  if ((source.parseDiagnostics ?? []).length > 0) {
    process.stderr.write(`cannot parse ${file}\n`);
    process.exit(2);
  }
  return source;
}
