// Every gate script is a check of scripts/checks/stages.mjs, which the pre-push hook, Paqad's checks stage and a job
// of .github/workflows/checks.yml run, so the checks stage never passes a tree a gate would refuse.
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { paqadRuns, prePushRuns, RUN_CHECKS, runsBeforePushAndInCi } from './ci/checks.js'

const root = join(import.meta.dirname, '..')

const GATES = [
  'format:check',
  'lint',
  'lint:go',
  'typecheck',
  'rules',
  'knip',
  'duplicates',
  'test:tooling',
  'build',
  'test:dockerproofs',
  'test:go',
]

void test('every gate script in package.json is one the checks stage runs', () => {
  const manifest = readFileSync(join(root, 'package.json'), 'utf8')
  const scripts = (JSON.parse(manifest) as { scripts: Record<string, string> }).scripts
  for (const gate of GATES) {
    assert.ok((scripts[gate] ?? '').length > 0, `package.json has no ${gate} script`)
    runsBeforePushAndInCi(`npm run ${gate}`)
  }
  for (const part of ['rest', 'framework', 'view'])
    runsBeforePushAndInCi(`node scripts/test-workspaces.mjs ${part}`)
  assert.deepEqual(paqadRuns(), [RUN_CHECKS], 'the checks stage runs more than the checks')
  assert.ok(prePushRuns().includes(RUN_CHECKS), 'the pre-push hook does not run the checks')
})
