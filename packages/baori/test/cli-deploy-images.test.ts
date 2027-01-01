import assert from 'node:assert/strict'
import { existsSync, readFileSync, writeFileSync } from 'node:fs'
import { test } from 'node:test'

import { deployCommand } from '../src/cli/deploy/deploy-command.js'
import { deployFlagsOf } from '../src/cli/deploy/deploy-flags.js'
import { recordDeploy, recordPath } from '../src/cli/deploy/release/release-history.js'
import { project } from './ship/first-policy-support.js'
import { releaseOf } from './ship/release-support.js'

const args = ['--target', 'aws', '--account', '123456789012', '--region', 'eu-west-3', '--images']

const said = {
  ok: true,
  step: 'read which images are needed',
  images: [
    { digest: 'sha256:a', needed_by: 'live' },
    { digest: 'sha256:b', needed_by: 'waiting-run' },
    { digest: 'sha256:c', needed_by: 'rollback' },
    { digest: 'sha256:d', needed_by: '' },
  ],
}

const answering = (line: object, calls: string[][]) => ({
  runDeploy: (given: readonly string[]) => {
    calls.push([...given])
    return Promise.resolve({ code: 0, stdout: JSON.stringify(line), stderr: '' })
  },
})

// @obligation AC-108
void test('AC-108: baori deploy --images names what needs each image, with the last five releases, and changes nothing', async () => {
  const p = project()
  try {
    const at = { root: p.io.cwd, target: 'aws', environment: 'production' }
    for (const n of [0, 1, 2, 3, 4, 5]) recordDeploy({ ...at, release: releaseOf(n) })
    const before = readFileSync(recordPath(at), 'utf8')
    const calls: string[][] = []
    assert.equal(await deployCommand(deployFlagsOf(args), p.io, answering(said, calls)), 0)
    const newest = [5, 4, 3, 2, 1].map((n) => releaseOf(n).digest).join(',')
    assert.deepEqual(calls[0]?.slice(-3), ['--images', '--approved', newest])
    assert.deepEqual(p.io.lines, [
      'sha256:a: needed by the live version',
      'sha256:b: needed by a run that is not finished',
      'sha256:c: needed for a rollback',
      'sha256:d: safe to delete',
      'Baori deletes no image. Delete one in your registry yourself.',
    ])
    assert.equal(calls.length, 1)
    assert.equal(readFileSync(recordPath(at), 'utf8'), before)
  } finally {
    p.drop()
  }
})

// @obligation AC-108
void test('AC-108: with no record, or one that cannot be read, the approved releases are unread and no image is called safe', async () => {
  const p = project()
  try {
    const at = { root: p.io.cwd, target: 'aws', environment: 'production' }
    const calls: string[][] = []
    const unknown = { ...said, images: [{ digest: 'sha256:d', needed_by: 'unknown' }] }
    await deployCommand(deployFlagsOf(args), p.io, answering(unknown, calls))
    assert.ok(!existsSync(recordPath(at)))
    recordDeploy({ ...at, release: releaseOf(0) })
    writeFileSync(recordPath(at), 'not a record')
    await deployCommand(deployFlagsOf(args), p.io, answering({ ok: true }, calls))
    assert.deepEqual(
      calls.map((call) => call.at(-1)),
      ['unread', 'unread'],
    )
    assert.match(p.io.lines.join('\n'), /sha256:d: unknown, so keep it\nNot everything/u)
    assert.doesNotMatch(p.io.lines.join('\n'), /: safe to delete/u)
    await assert.rejects(
      deployCommand(deployFlagsOf([...args, '--remove']), p.io, answering(said, calls)),
      /it only reads/u,
    )
    assert.equal(calls.length, 2)
  } finally {
    p.drop()
  }
})
