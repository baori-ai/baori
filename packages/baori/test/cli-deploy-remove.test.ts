import assert from 'node:assert/strict'
import { existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { deployCommand } from '../src/cli/deploy/deploy-command.js'
import { deployFlagsOf } from '../src/cli/deploy/deploy-flags.js'
import { recordDeploy, recordPath } from '../src/cli/deploy/release/release-history.js'
import { project, type Project } from './ship/first-policy-support.js'
import { releaseOf } from './ship/release-support.js'

const args = ['--target', 'aws', '--account', '123456789012', '--region', 'eu-west-3']
const staging = [...args, '--credentials', 'env', '--environment', 'staging', '--remove']

interface Ran {
  readonly calls: string[][]
  readonly run: (
    args: readonly string[],
  ) => Promise<{ code: number; stdout: string; stderr: string }>
}

function answering(line: object, code: number): Ran {
  const calls: string[][] = []
  return {
    calls,
    run: (args) => {
      calls.push([...args])
      return Promise.resolve({ code, stdout: JSON.stringify(line), stderr: '' })
    },
  }
}

function deployedTo(p: Project, environment: string): string {
  const at = { root: p.io.cwd, target: 'aws', environment }
  recordDeploy({ ...at, release: releaseOf(0) })
  return recordPath(at)
}

// @obligation AC-97
void test('AC-97: baori deploy --remove takes the environment away, lists what stays and drops its deployed record alone', async () => {
  const p = project()
  try {
    const [gone, other] = [deployedTo(p, 'staging'), deployedTo(p, 'production')]
    const go = answering({ ok: true, step: 'remove', kept_data: ['arn:aws:s3:::acme'] }, 0)
    assert.equal(await deployCommand(deployFlagsOf(staging), p.io, { runDeploy: go.run }), 0)
    const [call] = go.calls
    assert.match((call ?? []).join(' '), /--environment staging .*--remove/u)
    assert.equal(go.calls.length, 1, 'nothing is built, pushed or enrolled')
    assert.deepEqual([existsSync(gone), existsSync(other)], [false, true])
    assert.match(
      p.io.lines.join('\n'),
      /removed staging from aws\nkept, with its data: arn:aws:s3:::acme/u,
    )
    assert.equal(await deployCommand(deployFlagsOf(staging), p.io, { runDeploy: go.run }), 0)
    assert.ok(!existsSync(join(p.io.cwd, '.baori', 'trust')))
  } finally {
    p.drop()
  }
})

// @obligation AC-97
void test('AC-97: a removal from the laptop leaves the record a location gate keeps, also when the gate runs in the same project', async () => {
  const p = project()
  try {
    const folder = join(p.io.cwd, '.baori', 'connector', 'location-attached')
    const kept = join(folder, 'a'.repeat(64))
    mkdirSync(folder, { recursive: true })
    writeFileSync(kept, '{"environment_id":"baori-acme-staging"}')
    const gone = deployedTo(p, 'staging')
    const go = answering({ ok: true, step: 'remove', kept_data: [] }, 0)
    assert.equal(await deployCommand(deployFlagsOf(staging), p.io, { runDeploy: go.run }), 0)
    assert.ok(!existsSync(gone))
    assert.equal(readFileSync(kept, 'utf8'), '{"environment_id":"baori-acme-staging"}')
  } finally {
    p.drop()
  }
})

// @obligation AC-97
void test('AC-97: a removal refused for runs that are not finished names them and keeps the deployed record', async () => {
  const p = project()
  try {
    const kept = deployedTo(p, 'staging')
    const go = answering(
      {
        ok: false,
        step: 'remove the environment',
        code: 'gate-runs-waiting',
        message: '3 not finished, the oldest started at 2026-12-28T08:15:00Z',
        recover: 'Let these runs finish.',
      },
      2,
    )
    await assert.rejects(
      deployCommand(deployFlagsOf(staging), p.io, { runDeploy: go.run }),
      /gate-runs-waiting[\s\S]*3 not finished/u,
    )
    assert.ok(existsSync(kept))
  } finally {
    p.drop()
  }
})

void test('--remove with a flag that deploys is refused before the program runs', async () => {
  const p = project()
  try {
    const go = answering({ ok: true }, 0)
    for (const more of [['--estimate'], ['--to', 'https://a.example'], ['--sign-key', 'k']])
      await assert.rejects(
        deployCommand(deployFlagsOf([...staging, ...more]), p.io, { runDeploy: go.run }),
        /it deploys nothing/u,
      )
    assert.equal(go.calls.length, 0)
  } finally {
    p.drop()
  }
})
