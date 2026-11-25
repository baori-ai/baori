// @paqad-rule-script
// rule_id: RL-cc7d
// source: docs/instructions/rules/baori/constitution.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const SKIP = /(^|\/)(node_modules|dist)\/|^\.paqad\/scripts\/rules\/.*\/__fixtures__\/|^(\.paqad|\.claude|\.codex|\.idea)\//;
const ALLOWED = new Set([
  'modernc.org/sqlite',
  'github.com/jackc/pgx/v5',
  'github.com/go-sql-driver/mysql',
  'github.com/santhosh-tekuri/jsonschema/v6',
  'github.com/sigstore/sigstore-go',
]);
const SINGLE = /^\s*require\s+(\S+)\s+\S+/;
const OPEN = /^\s*require\s*\(\s*$/;
const ENTRY = /^\s*(\S+)\s+\S+/;
for (const file of files) {
  if (SKIP.test(file) || !/(^|\/)go\.mod$/.test(file)) continue;
  let text;
  try { text = readFileSync(join(projectRoot, file), 'utf8'); } catch (error) { if (error.code === 'ENOENT') continue; process.stderr.write(`cannot read ${file}: ${error.message}\n`); process.exit(2); }
  let inBlock = false;
  text.split('\n').forEach((line, i) => {
    let module = null;
    if (OPEN.test(line)) { inBlock = true; return; }
    if (inBlock && /^\s*\)/.test(line)) { inBlock = false; return; }
    if (inBlock) module = (line.match(ENTRY) || [])[1] || null;
    else module = (line.match(SINGLE) || [])[1] || null;
    if (!module || module.startsWith('//') || /\/\/\s*indirect\b/.test(line) || ALLOWED.has(module)) return;
    findings.push({
      file,
      line: i + 1,
      message: `${file} requires ${module} directly. Fix: remove it; the runtime allows only modernc.org/sqlite, github.com/jackc/pgx/v5, github.com/go-sql-driver/mysql, github.com/santhosh-tekuri/jsonschema/v6 and github.com/sigstore/sigstore-go (imported only by runtime/internal/dsse/keyless) beside the standard library.`,
      severity: 'high',
    });
  });
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-cc7d', kind: 'deterministic', findings }));
