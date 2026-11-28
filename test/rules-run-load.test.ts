// @obligation AC-32
// @obligation LW-12
import assert from 'node:assert/strict'
import { test } from 'node:test'

import { DemoProject } from './rules-harness.js'

const HANG = '.paqad/scripts/rules/demo/002-hang.mjs'
const HANG_FIXTURES = '.paqad/scripts/rules/demo/002-hang/__fixtures__'
const STUB = `// @paqad-rule-script
// rule_id: RL-aaaa
// source: docs/rules.md
// kind: deterministic
// scope: changed-files
// runtime: node
import { readFileSync } from 'node:fs'
const { files } = JSON.parse(readFileSync(0, 'utf8'))
if (files.includes('hang.txt')) Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0)
else {
  const findings = files
    .filter((file) => file.endsWith('bad.txt'))
    .map((file) => ({ file, line: 1, message: 'Holds the bad word.', severity: 'info' }))
  process.stdout.write(JSON.stringify({ rule_id: 'RL-aaaa', kind: 'deterministic', findings }))
}
`

const twoScripts = (): DemoProject => {
  const project = new DemoProject()
  project.write(HANG, STUB)
  project.write(`${HANG_FIXTURES}/pass/ok.txt`, 'fine\n')
  project.write(`${HANG_FIXTURES}/fail/bad.txt`, 'BAD\n')
  const demo = '.paqad/scripts/rules/demo/001-no-bad.mjs'
  const scripts = [demo, HANG].map((path) => ({
    path,
    kind: 'deterministic',
    runtime: 'node',
    scope: 'changed-files',
    fixtures_passed: true,
  }))
  project.editRules({ scripts })
  project.track()
  return project
}

void test('AC-32: a script that hangs is stopped at the limit and named, and the rest still run', () => {
  const project = twoScripts()
  try {
    project.write('hang.txt', 'x\n')
    project.write('src/a.txt', 'BAD\n')
    project.track()
    const started = Date.now()
    const { status, out } = project.run({
      ...process.env,
      BAORI_RULES_SCRIPT_TIMEOUT_MS: '2000',
    })
    assert.ok(Date.now() - started < 60_000, 'the run did not stop at the limit')
    assert.notEqual(status, 0, out)
    assert.match(out, /002-hang\.mjs: /)
    assert.match(out, /timed out|did not run/)
    assert.match(out, /src\/a\.txt:3 RL-aaaa Holds the bad word\./)
  } finally {
    project.close()
  }
})

void test('AC-32: without a hanging file both stub scripts run and the limit is not hit', () => {
  const project = twoScripts()
  try {
    const { status, out } = project.run({ ...process.env, BAORI_RULES_SCRIPT_TIMEOUT_MS: '20000' })
    assert.equal(status, 0, out)
    assert.doesNotMatch(out, /timed out/)
  } finally {
    project.close()
  }
})

void test('AC-32: a timeout override that is not a whole number is refused with the fix', () => {
  const project = twoScripts()
  try {
    const { status, out } = project.run({ ...process.env, BAORI_RULES_SCRIPT_TIMEOUT_MS: 'soon' })
    assert.equal(status, 2, out)
    assert.match(out, /BAORI_RULES_SCRIPT_TIMEOUT_MS.*positive whole number/)
  } finally {
    project.close()
  }
})
