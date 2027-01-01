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
const PRESENCE_MODULE = 'helpers/presence/linux/go.mod';
const PRESENCE_ALLOWED = new Set(['github.com/miekg/pkcs11']);
const FIX_RUNTIME = 'Fix: remove it; the runtime allows only modernc.org/sqlite, github.com/jackc/pgx/v5, github.com/go-sql-driver/mysql, github.com/santhosh-tekuri/jsonschema/v6 and github.com/sigstore/sigstore-go (imported only by runtime/internal/dsse/keyless) beside the standard library.';
const FIX_PRESENCE = 'Fix: remove it; the Linux presence helper allows only github.com/miekg/pkcs11 beside the standard library.';
const SINGLE = /^\s*require\s+(\S+)\s+\S+/;
const OPEN = /^\s*require\s*\(\s*$/;
const ENTRY = /^\s*(\S+)\s+\S+/;
for (const file of files) {
  if (SKIP.test(file) || !/(^|\/)go\.mod$/.test(file)) continue;
  let text;
  try { text = readFileSync(join(projectRoot, file), 'utf8'); } catch (error) { if (error.code === 'ENOENT') continue; process.stderr.write(`cannot read ${file}: ${error.message}\n`); process.exit(2); }
  const presence = file === PRESENCE_MODULE;
  const allowed = presence ? PRESENCE_ALLOWED : ALLOWED;
  let inBlock = false;
  text.split('\n').forEach((line, i) => {
    let module = null;
    if (OPEN.test(line)) { inBlock = true; return; }
    if (inBlock && /^\s*\)/.test(line)) { inBlock = false; return; }
    if (inBlock) module = (line.match(ENTRY) || [])[1] || null;
    else module = (line.match(SINGLE) || [])[1] || null;
    if (!module || module.startsWith('//') || /\/\/\s*indirect\b/.test(line) || allowed.has(module)) return;
    findings.push({
      file,
      line: i + 1,
      message: `${file} requires ${module} directly. ${presence ? FIX_PRESENCE : FIX_RUNTIME}`,
      severity: 'high',
    });
  });
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-cc7d', kind: 'deterministic', findings }));
