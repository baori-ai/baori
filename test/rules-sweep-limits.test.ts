import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { DemoProject, demoFixtures, demoScript, type Outcome } from './rules-harness.js'

const judge = (
  prepare: (project: DemoProject) => void,
  check: (outcome: Outcome) => void,
): void => {
  const project = new DemoProject()
  try {
    prepare(project)
    check(project.run())
  } finally {
    project.close()
  }
}

void test('FR-51: the sweep reads a tracked file as it is on disk, not as it was committed', () => {
  const project = new DemoProject()
  try {
    project.write('src/a.txt', 'BAD\n')
    project.track()
    project.git('-c', 'user.name=t', '-c', 'user.email=t@t', 'commit', '-qm', 'red')
    assert.notEqual(project.run().status, 0)
    project.write('src/a.txt', 'fine\n')
    assert.equal(project.run().status, 0, 'an uncommitted fix turns a red commit green')
    project.write('src/a.txt', 'BAD\n')
    project.git('add', 'src/a.txt')
    project.write('src/a.txt', 'fine\n')
    assert.equal(project.run().status, 0, 'a staged bad version is not what the sweep reads')
  } finally {
    project.close()
  }
})

void test('FR-51: a tracked file deleted from disk is not judged at all', () => {
  const project = new DemoProject()
  try {
    project.write('src/a.txt', 'BAD\n')
    project.track()
    assert.notEqual(project.run().status, 0)
    project.remove('src/a.txt')
    assert.equal(project.run().status, 0)
  } finally {
    project.close()
  }
})

void test('FR-51: an untracked file can turn a script that walks a folder green', () => {
  const project = new DemoProject()
  const walks = `// @paqad-rule-script
// rule_id: RL-aaaa
// source: docs/rules.md
// kind: deterministic
// scope: whole-tree
// runtime: node
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'))
const folder = join(projectRoot, 'src')
const names = existsSync(folder) ? readdirSync(folder) : []
const good = names.some((name) => readFileSync(join(folder, name), 'utf8').includes('GOOD'))
const judged = files.includes('src/tracked.txt') || files.includes('bad.txt')
const file = files.includes('bad.txt') ? 'bad.txt' : 'src/tracked.txt'
const findings = judged && !good ? [{ file, line: 1, message: 'No file says GOOD.', severity: 'high' }] : []
process.stdout.write(JSON.stringify({ rule_id: 'RL-aaaa', kind: 'deterministic', findings }))
`
  try {
    project.write(demoScript, walks)
    project.write(`${demoFixtures}/pass/src/tracked.txt`, 'GOOD\n')
    project.remove(`${demoFixtures}/pass/ok.txt`)
    project.write('src/tracked.txt', 'plain\n')
    project.track()
    const red = project.run()
    assert.notEqual(red.status, 0, red.out)
    assert.match(red.out, /src\/tracked\.txt:1 RL-aaaa No file says GOOD/)
    project.write('src/untracked.txt', 'GOOD\n')
    const green = project.run()
    assert.equal(green.status, 0, green.out)
  } finally {
    project.close()
  }
})

void test('INV-3: AC-6: a run never reuses a report, so what broke since then is seen', () => {
  const project = new DemoProject()
  try {
    const text = readFileSync(join(project.dir, demoScript), 'utf8')
    project.write(demoScript, `${text}\nprocess.exit(process.env.GONE ? 2 : 0)\n`)
    project.track()
    assert.equal(project.run().status, 0)
    const gone = project.run({ ...process.env, GONE: '1' })
    assert.notEqual(gone.status, 0, gone.out)
    assert.doesNotMatch(gone.out, /no findings/)
  } finally {
    project.close()
  }
})

void test('AC-6: a rule script own fixtures are left out, while every other path is not', () => {
  judge(
    () => undefined,
    ({ status, out }) => {
      assert.equal(status, 0, out)
      assert.doesNotMatch(out, /__fixtures__\/fail\/bad\.txt/)
    },
  )
  for (const path of [
    'src/__fixtures__/fail/a.txt',
    'packages/view/src/__fixtures__/fail/a.txt',
    'nested/.paqad/scripts/rules/demo/__fixtures__/fail/a.txt',
  ]) {
    judge(
      (project) => {
        project.write(path, 'BAD\n')
        project.track()
      },
      ({ status, out }) => {
        assert.notEqual(status, 0, out)
        assert.ok(out.includes(path), out)
      },
    )
  }
  judge(
    (project) => {
      project.write('src/fixtures/fail/a.txt', 'BAD\n')
      project.track()
    },
    ({ status }) => {
      assert.notEqual(status, 0)
    },
  )
})
