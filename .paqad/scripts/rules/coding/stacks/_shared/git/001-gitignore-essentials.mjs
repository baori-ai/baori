// @paqad-rule-script
// rule_id: RL-ea76
// source: docs/instructions/rules/coding/stacks/_shared/git.md
// kind: deterministic
// scope: whole-tree
// runtime: node
// false_positive_surface: "An ignore pattern written in a form this script does not recognise, such as a character class."
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];

// Each entry the root .gitignore must ignore, with the pattern lines that cover it.
const REQUIRED = [
  { entry: 'node_modules', why: 'installed dependencies', covers: /^(\/|\*\*\/)?node_modules\/?$/ },
  { entry: 'dist', why: 'build output', covers: /^(\/|\*\*\/)?dist\/?$/ },
  { entry: 'runtime/bin', why: 'the compiled guard binary', covers: /^(\/?runtime\/bin|(\*\*\/)?bin|\/?runtime\/bin\/\*\*?)\/?$/ },
  { entry: '.env', why: 'local secrets', covers: /^(\/|\*\*\/)?(\.env\*?|\*\.env|\.env\/)$/ },
];

if (files.length > 0) {
  let text = null;
  try { text = readFileSync(join(projectRoot, '.gitignore'), 'utf8'); } catch { /* reported below */ }
  if (text === null) {
    findings.push({
      file: '.gitignore',
      message: `The root has no .gitignore. Fix: add one that ignores ${REQUIRED.map((r) => r.entry).join(', ')}.`,
      severity: 'high',
    });
  } else {
    const state = new Map(REQUIRED.map((r) => [r.entry, false]));
    for (const raw of text.split('\n')) {
      const line = raw.replace(/\s+$/, '');
      if (!line || line.startsWith('#')) continue;
      const negated = line.startsWith('!');
      const pattern = negated ? line.slice(1) : line;
      for (const r of REQUIRED) if (r.covers.test(pattern)) state.set(r.entry, !negated);
    }
    for (const r of REQUIRED) {
      if (state.get(r.entry)) continue;
      findings.push({
        file: '.gitignore',
        message: `The root .gitignore does not ignore '${r.entry}' (${r.why}). Fix: add the line '${r.entry}${r.entry === '.env' ? '' : '/'}' to the root .gitignore.`,
        severity: 'high',
      });
    }
  }
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-ea76', kind: 'deterministic', findings }));
