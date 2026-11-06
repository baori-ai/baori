// @paqad-rule-script
// rule_id: RL-7b98
// source: docs/instructions/rules/baori/code-shape.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const SKIP = /(^|\/)(node_modules|dist|vendor)\/|^\.paqad\/scripts\/rules\/.*\/__fixtures__\/|^(\.paqad|\.claude|\.codex|\.idea)\//;
const DIRECTIVE = /^\/\/(go:|nolint|lint:|line |export |extern |\s*\+build)/;
const GENERATED = /^\/\/ Code generated .* DO NOT EDIT\.$/m;
const CODE = [/\{\s*$/, /^\}/, /^\w+(\s*,\s*\w+)*\s*:=/, /^\w+(\.\w+)*\([^)]*\)$/, /^import\s+["(]/];
const MESSAGES = {
  body: 'Comment inside a function body. Fix: delete it and put the reason in the module doc under docs/modules/.',
  trailing: 'Comment at the end of a line of code. Fix: delete it, or move it onto its own line above the declaration as a doc comment.',
  dead: 'Commented-out code. Fix: delete it; git history keeps the old version.',
};

function scan(text) {
  const comments = [];
  const pending = [];
  const bodies = [];
  let depth = 0, paren = 0, line = 1, lineHasCode = false, typeBrace = false;
  for (let i = 0; i < text.length; i++) {
    const ch = text[i];
    if (ch === '\n') {
      line++;
      lineHasCode = false;
      while (pending.length && pending.at(-1).paren >= paren && pending.at(-1).depth === depth) pending.pop();
      continue;
    }
    if (/\s/.test(ch)) continue;
    if (ch === '/' && (text[i + 1] === '/' || text[i + 1] === '*')) {
      const block = text[i + 1] === '*';
      const stop = block ? text.indexOf('*/', i + 2) : text.indexOf('\n', i);
      const end = stop < 0 ? text.length : block ? stop + 2 : stop;
      const raw = text.slice(i, end);
      comments.push({ line, raw, trailing: lineHasCode, inBody: bodies.length > 0 });
      line += (raw.match(/\n/g) ?? []).length;
      i = end - 1;
      continue;
    }
    lineHasCode = true;
    if (ch === '"' || ch === "'" || ch === '`') {
      let j = i + 1;
      while (j < text.length && text[j] !== ch) {
        if (ch !== '`' && text[j] === '\\') j++;
        else if (text[j] === '\n') line++;
        j++;
      }
      i = j;
      continue;
    }
    const word = /^[A-Za-z_]\w*/.exec(text.slice(i, i + 32))?.[0];
    if (word) {
      if (word === 'func') pending.push({ paren, depth });
      typeBrace = word === 'interface' || word === 'struct';
      i += word.length - 1;
      continue;
    }
    if (ch === '(') paren++;
    else if (ch === ')') {
      paren--;
      while (pending.length && pending.at(-1).paren > paren) pending.pop();
    } else if (ch === '{') {
      const open = pending.at(-1);
      depth++;
      if (!typeBrace && open && open.paren === paren && open.depth === depth - 1) {
        pending.pop();
        bodies.push(depth);
      }
    } else if (ch === '}') {
      if (bodies.at(-1) === depth) bodies.pop();
      depth--;
    }
    typeBrace = false;
  }
  return comments;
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
  if (!file.endsWith('.go') || SKIP.test(file)) continue;
  let text;
  try {
    text = readFileSync(join(projectRoot, file), 'utf8');
  } catch (error) {
    if (error.code === 'ENOENT') continue;
    process.stderr.write(`cannot read ${file}: ${error.message}\n`);
    process.exit(2);
  }
  const packageAt = text.search(/^package\s/m);
  if (GENERATED.test(packageAt < 0 ? text : text.slice(0, packageAt))) continue;
  report(file, scan(text));
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-7b98', kind: 'deterministic', findings }));
