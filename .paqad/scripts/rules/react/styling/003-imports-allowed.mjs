// @paqad-rule-script
// rule_id: RL-2d58
// source: docs/instructions/rules/react/styling.md
// kind: deterministic
// scope: changed-files
// runtime: node
// false_positive_surface: "Reads import, export from, import(), require() and CSS @import in the view source, so a CSS framework, UI kit or icon pack cannot arrive through the root manifest either. A computed module name and a copy of the code pasted into the view are not seen."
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
const IN_SCOPE = /^packages\/view\/src\/.*\.(ts|tsx|js|jsx|mjs|css)$/;
const ALLOWED = ['react', 'react-dom', '@dagrejs/dagre'];
const INSIDE = /^(?:\.{0,2}\/|node:|@baori\/)/;
const CSS_IMPORT = /@import\s+(?:url\(\s*)?['"]?([^'")\s;]+)/g;
const lineOf = (text, index) => text.slice(0, index).split('\n').length;
const allowed = (name) => INSIDE.test(name) || ALLOWED.some((one) => name === one || name.startsWith(`${one}/`));

function add(file, line, name) {
  findings.push({
    file,
    line,
    message: `The view imports '${name}', outside ${ALLOWED.join(', ')} and @baori/*. No CSS framework, UI kit or icon pack. Fix: remove it; adding a package needs a ruling from the owner.`,
    severity: 'high',
  });
}

function moduleNamed(node) {
  if (ts.isImportDeclaration(node) || ts.isExportDeclaration(node)) return node.moduleSpecifier;
  if (ts.isImportEqualsDeclaration(node) && ts.isExternalModuleReference(node.moduleReference)) return node.moduleReference.expression;
  if (!ts.isCallExpression(node) || node.arguments.length !== 1) return undefined;
  const call = node.expression.kind === ts.SyntaxKind.ImportKeyword || (ts.isIdentifier(node.expression) && node.expression.text === 'require');
  return call ? node.arguments[0] : undefined;
}

function checkScript(file, text) {
  const source = parsed(ts, file, text);
  const visit = (node) => {
    const named = moduleNamed(node);
    if (named && ts.isStringLiteralLike(named) && !allowed(named.text)) {
      add(file, source.getLineAndCharacterOfPosition(node.getStart(source)).line + 1, named.text);
    }
    ts.forEachChild(node, visit);
  };
  visit(source);
}

function checkCss(file, text) {
  for (const m of text.matchAll(CSS_IMPORT)) {
    if (!allowed(m[1])) add(file, lineOf(text, m.index), m[1]);
  }
}

for (const file of files) {
  if (!IN_SCOPE.test(file)) continue;
  const text = readFileSync(join(projectRoot, file), 'utf8');
  if (file.endsWith('.css')) checkCss(file, text);
  else checkScript(file, text);
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-2d58', kind: 'deterministic', findings }));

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
