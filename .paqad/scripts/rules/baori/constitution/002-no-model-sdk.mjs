// @paqad-rule-script
// rule_id: RL-8808
// source: docs/instructions/rules/baori/constitution.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "Host names in comments and test files are not checked (a package.json is checked whole, as it has no comments), nor in Go files directly inside runtime/internal/models/<driver>/, the guard's model adapters; a string that only looks like an import inside a template literal could match."
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const SKIP = /(^|\/)(node_modules|dist)\/|^\.paqad\/scripts\/rules\/.*\/__fixtures__\/|^(\.paqad|\.claude|\.codex|\.idea)\/|^(AGENTS|CLAUDE)\.md$|^docs\/instructions\/(rules\/(_shared|coding|content|security)|workflows)\//;
const IN_SCOPE = /^(packages|runtime)\//;
const CODE = /\.(ts|tsx|mts|cts|js|mjs|cjs)$/;
const TEST = /(\.test\.[cm]?[jt]sx?|_test\.go)$|(^|\/)test\//;
const SDK = /^(openai|@anthropic-ai\/sdk|@google\/genai|@google\/generative-ai|@mistralai\/mistralai|cohere-ai|groq-sdk|ollama|ai|langchain|@aws-sdk\/client-bedrock-runtime|@ai-sdk\/[^/]+|@langchain\/[^/]+)(\/.*)?$/;
const GO_SDK = /^github\.com\/(openai|anthropics)\/|^github\.com\/sashabaranov\/go-openai(\/|$)/;
const ADAPTER = /^runtime\/internal\/models\/[^/]+\/[^/]+\.go$/;
const HOST = /\b(api\.openai\.com|api\.anthropic\.com|generativelanguage\.googleapis\.com|api\.mistral\.ai|api\.cohere\.ai|api\.groq\.com)\b/;
const IMPORT = /(?:\bfrom\s*|\bimport\s*\(?\s*|\brequire\s*\(\s*)['"]([^'"]+)['"]/g;
const COMMENT = /^\s*(\/\/|\/\*|\*|#)/;
const DEP_KEYS = ['dependencies', 'devDependencies', 'peerDependencies', 'optionalDependencies'];
const WHY = 'model calls belong to the guard\'s adapters, which live only in runtime/internal/models/<driver>/';

const add = (file, line, message) => findings.push({ file, line, message, severity: 'high' });

for (const file of files) {
  if (SKIP.test(file) || !IN_SCOPE.test(file)) continue;
  const isPkg = /(^|\/)package\.json$/.test(file);
  const isGo = file.endsWith('.go');
  if (!isPkg && !isGo && !CODE.test(file)) continue;
  let text;
  try { text = readFileSync(join(projectRoot, file), 'utf8'); } catch (error) { if (error.code === 'ENOENT') continue; process.stderr.write(`cannot read ${file}: ${error.message}\n`); process.exit(2); }
  const lines = text.split('\n');
  if (isPkg) {
    let pkg;
    try { pkg = JSON.parse(text); } catch { findings.push({ file, line: 1, severity: 'high', message: `${file} is not valid JSON, so this rule cannot read it. Fix: correct the JSON.` }); continue; }
    for (const key of DEP_KEYS) {
      for (const name of Object.keys(pkg[key] ?? {})) {
        if (!SDK.test(name)) continue;
        const at = lines.findIndex((l) => l.includes(`"${name}"`));
        add(file, at + 1 || 1, `${file} lists the model SDK "${name}" in ${key}. Fix: remove it; ${WHY}.`);
      }
    }
    lines.forEach((line, i) => {
      const h = HOST.exec(line);
      if (h) add(file, i + 1, `${file} names the model API host ${h[1]}. Fix: remove it; ${WHY}.`);
    });
    continue;
  }
  let inBlock = false;
  lines.forEach((line, i) => {
    if (isGo) {
      if (/^\s*import\s*\($/.test(line)) { inBlock = true; return; }
      if (inBlock && /^\s*\)/.test(line)) { inBlock = false; return; }
      const re = inBlock ? /^\s*(?:[\w.]+\s+)?"([^"]+)"/ : /^\s*import\s+(?:[\w.]+\s+)?"([^"]+)"/;
      const m = re.exec(line);
      if (m && GO_SDK.test(m[1])) add(file, i + 1, `${file} imports the model SDK "${m[1]}". Fix: remove the import; ${WHY}.`);
    } else {
      for (const m of line.matchAll(IMPORT)) {
        if (SDK.test(m[1])) add(file, i + 1, `${file} imports the model SDK "${m[1]}". Fix: remove the import; ${WHY}.`);
      }
    }
    if (TEST.test(file) || COMMENT.test(line) || ADAPTER.test(file)) return;
    const h = HOST.exec(line);
    if (h) add(file, i + 1, `${file} names the model API host ${h[1]}. Fix: remove it; ${WHY}.`);
  });
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-8808', kind: 'deterministic', findings }));
