// @paqad-rule-script
// rule_id: RL-32b5
// source: docs/instructions/rules/baori/typescript.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
import { readFileSync } from 'node:fs';
import { basename, join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const ESLINT = /^(eslint\.config\.(js|mjs|cjs|ts|mts|cts)|\.eslintrc(\.(js|cjs|json|yaml|yml))?)$/;
const PRETTIER = /^(\.prettierrc(\.(json|json5|yaml|yml|toml|js|cjs|mjs|ts|mts|cts))?|prettier\.config\.(js|cjs|mjs|ts|mts|cts))$/;
const SKIP = new RegExp(
  '(^|/)(node_modules|dist)/|^\\.paqad/scripts/rules/.*/__fixtures__/|^(\\.paqad|\\.claude|\\.codex|\\.idea)/' +
    '|^docs/instructions/(rules/(_shared|coding|content|security)|workflows)/',
);
const EXPECTED = { semi: false, singleQuote: true, trailingComma: 'all', printWidth: 100 };

function checkRootPrettier(file) {
  let text;
  let config;
  try { text = readFileSync(join(projectRoot, file), 'utf8'); } catch (error) { if (error.code === 'ENOENT') return; process.stderr.write(`cannot read ${file}: ${error.message}\n`); process.exit(2); }
  try { config = JSON.parse(text); } catch { findings.push({ file, line: 1, severity: 'high', message: `${file} is not valid JSON, so this rule cannot read it. Fix: correct the JSON.` }); return; }
  const lines = text.split('\n');
  for (const [key, want] of Object.entries(EXPECTED)) {
    if (config?.[key] === want) continue;
    const idx = lines.findIndex((l) => l.includes(`"${key}"`));
    const has = config && typeof config === 'object' && key in config;
    const what = has ? `sets ${key} to ${JSON.stringify(config[key])}` : `does not set ${key}`;
    findings.push({
      file,
      line: idx < 0 ? 1 : idx + 1,
      message: `.prettierrc.json ${what}, not ${JSON.stringify(want)}. Fix: set "${key}": ${JSON.stringify(want)}.`,
      severity: 'high',
    });
  }
}

for (const file of files) {
  if (SKIP.test(file)) continue;
  const name = basename(file);
  const tool = ESLINT.test(name) ? 'ESLint' : PRETTIER.test(name) ? 'Prettier' : null;
  if (!tool) continue;
  if (file === '.prettierrc.json') {
    checkRootPrettier(file);
    continue;
  }
  if (!file.includes('/')) continue;
  const root = tool === 'ESLint' ? 'eslint.config.js' : '.prettierrc.json';
  findings.push({
    file,
    line: 1,
    message: `${tool} config ${file} sits below the repository root. Fix: delete it and put any change in the root ${root}, scoped with a files pattern if it applies to one package.`,
    severity: 'high',
  });
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-32b5', kind: 'deterministic', findings }));
