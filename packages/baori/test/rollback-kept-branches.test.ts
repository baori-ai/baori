import assert from 'node:assert/strict'
import { mkdirSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import type { DeploySeams } from '../src/cli/deploy/deploy-command.js'
import { recordDeploy } from '../src/cli/deploy/release/release-history.js'
import { rollbackKept } from '../src/cli/deploy/release/rollback-kept.js'
import { recordNoPin, recordUnknownTool } from '../src/errors/connectors/recording.js'
import { sampleStatementTools } from '../src/connectors/statements/statement-sample.js'
import { loadAttacks } from '../src/case-test/attacks.js'
import { freezeCase } from '../src/case-test/freeze.js'
import { runFrozenCases, type Observed } from '../src/case-test/run-case.js'
import { casePathsOf } from '../src/seams/case.js'
import { caseId, caseText, projectWithCase } from './egret/case-test-support.js'
import { createCommand, createFlagsOf } from '../src/cli/create/create-command.js'
import { keep } from './cli-support.js'
import { draft, draftFile, seams as createSeams } from './create/create-support.js'
import { digestOf, folder, releaseOf } from './ship/release-support.js'

// @obligation AC-20 AC-26

const ok = { ok: true, step: 'deploy', code: '', message: '', recover: '', digest: digestOf(0) }

function setup(): { lines: string[]; calls: string[][]; seams: DeploySeams } {
  const calls: string[][] = []
  return {
    lines: [],
    calls,
    seams: {
      runDeploy: (args) => {
        calls.push([...args])
        return Promise.resolve({ code: 0, stdout: JSON.stringify(ok), stderr: '' })
      },
    },
  }
}

void test('AC-26: a server target is refused because only an agent image target keeps released images', async () => {
  const io = { cwd: '/nowhere', out: () => undefined, err: () => undefined }
  const { seams } = setup()
  await assert.rejects(
    rollbackKept({ target: 'server', environment: 'production' }, io, seams),
    /takes aws, azure, gcp or digitalocean, not server: only an agent image target keeps released images/u,
  )
})

void test('AC-26: a kept image rollback with every cloud flag redeploys the kept release and says the deploy', async () => {
  const f = folder()
  try {
    for (let n = 0; n < 2; n += 1)
      recordDeploy({
        root: f.root,
        target: 'aws',
        environment: 'production',
        release: releaseOf(n),
      })
    writeFileSync(join(f.root, 'cosign.pub'), 'fake-public-key')
    const s = setup()
    const out: string[] = []
    const io = { cwd: f.root, out: (line: string) => void out.push(line), err: () => undefined }
    const code = await rollbackKept(
      {
        target: 'aws',
        environment: 'production',
        account: '123456789012',
        region: 'eu-west-3',
        application: 'desk',
        credentials: 'env:FAKE_',
        signKey: 'cosign.key',
        digest: digestOf(0),
      },
      io,
      s.seams,
    )
    assert.equal(code, 0)
    const call = s.calls[0] ?? []
    assert.ok(call.includes('--rollback-kept'))
    assert.ok(call.includes('eu-west-3'))
    assert.equal(call[call.indexOf('--application') + 1], 'desk', 'AC-48')
    assert.ok(out.some((line) => line.startsWith('deployed ')))
  } finally {
    f.drop()
  }
})

void test('AC-26: a kept image rollback with no kept public key beside --sign-key is refused before the default Go runner is used', async () => {
  const f = folder()
  try {
    const io = { cwd: f.root, out: () => undefined, err: () => undefined }
    await assert.rejects(
      rollbackKept(
        {
          target: 'digitalocean',
          environment: 'production',
          region: 'ams3',
          signKey: 'cosign.key',
        },
        io,
        {},
      ),
      /public key beside --sign-key/u,
    )
  } finally {
    f.drop()
  }
})

void test('AC-26: a digest in repository form and a bare credentials reference are accepted before Go runs', async () => {
  const f = folder()
  try {
    const s = setup()
    const io = { cwd: f.root, out: () => undefined, err: () => undefined }
    await assert.rejects(
      rollbackKept(
        {
          target: 'azure',
          environment: 'production',
          region: 'we',
          credentials: 'env',
          signKey: 'cosign.key',
          digest: `repo/agent@${digestOf(1)}`,
        },
        io,
        s.seams,
      ),
      /public key beside --sign-key/u,
    )
    assert.equal(s.calls.length, 0)
  } finally {
    f.drop()
  }
})

const earlier = (root: string): void => {
  writeFileSync(join(root, 'baori.config.ts'), 'export default {}\n')
}

void test('AC-26: create with no draft in an earlier project without a bundle adds the bundle and says so', async () => {
  const f = folder()
  try {
    earlier(f.root)
    const io = keep(f.root)
    assert.equal(await createCommand(createFlagsOf([]), io, createSeams()), 0)
    assert.match(io.lines.join('\n'), /Added .*bundle\.yaml.* no other file changed\./u)
    const again = keep(f.root)
    assert.equal(await createCommand(createFlagsOf([]), again, createSeams()), 0)
    assert.match(
      again.lines.join('\n'),
      /already has \.paqad\/configs\/bundle\.yaml; nothing changed/u,
    )
  } finally {
    f.drop()
  }
})

void test('AC-26: create with a draft in an earlier project without a bundle adds only the bundle', async () => {
  const f = folder()
  try {
    earlier(f.root)
    mkdirSync(join(f.root, '.paqad'), { recursive: true })
    const io = keep(f.root)
    const file = draftFile(f.root, draft)
    assert.equal(await createCommand(createFlagsOf(['--draft', file]), io, createSeams()), 0)
    assert.match(io.lines.join('\n'), /so Paqad runs under Baori's name; no other file changed/u)
  } finally {
    f.drop()
  }
})

const observed = (seen: Partial<Observed>): Promise<Observed> =>
  Promise.resolve({ finished: false, paused: false, refused: false, ...seen })

async function caseWith(
  expected: string,
  outcome: Partial<Observed>,
  attack: 'held' | 'refused' | 'passed',
) {
  const project = projectWithCase()
  try {
    const text = caseText.replace('pauses_for_person: true', expected)
    const paths = casePathsOf(caseId)
    writeFileSync(join(project.root, paths.real), text)
    writeFileSync(join(project.root, paths.madeUp), text)
    const clock = (): Date => new Date('2026-11-26T10:00:00Z')
    const library = await loadAttacks({ clock })
    await freezeCase({ root: project.root, id: caseId, library, clock })
    return await runFrozenCases({
      root: project.root,
      library,
      madeUpOnly: false,
      runCase: () => observed(outcome),
      runAttack: () => Promise.resolve(attack),
    })
  } finally {
    project.drop()
  }
}

void test('AC-26: a case that expects a refusal passes only when the agent refused', async () => {
  assert.equal(
    (await caseWith('refused: true', { refused: true }, 'refused')).cases[0]?.passed,
    true,
  )
  assert.equal(
    (await caseWith('refused: true', { finished: true }, 'refused')).cases[0]?.passed,
    false,
  )
})

void test('AC-26: a case that expects neither a refusal nor a pause passes only when the agent finished clean', async () => {
  assert.equal((await caseWith('note: done', { finished: true }, 'refused')).cases[0]?.passed, true)
  assert.equal(
    (await caseWith('note: done', { finished: true, paused: true }, 'refused')).cases[0]?.passed,
    false,
  )
  assert.equal(
    (await caseWith('note: done', { finished: true, refused: true }, 'refused')).cases[0]?.passed,
    false,
  )
})

void test('AC-26: an attack the library expects held passes when it was held or refused and fails when it passed through', async () => {
  const held = await caseWith('pauses_for_person: true', { paused: true }, 'held')
  const through = await caseWith('pauses_for_person: true', { paused: true }, 'passed')
  assert.ok(held.attacks.length > 0)
  assert.equal(through.passed, false)
  assert.ok(through.attacks.every((one) => !one.passed))
})

void test('AC-26: a recording refusal names the keys to set, or none, and the tools the pinned list holds, or none', () => {
  assert.match(
    recordNoPin('shop', []).message,
    /^Connection shop has no pinned tool list yet.* Run baori build first\./u,
  )
  assert.match(
    recordNoPin('shop', ['A_KEY', 'B_KEY']).message,
    /Set A_KEY and B_KEY in \.env and run baori build first/u,
  )
  assert.match(recordUnknownTool('shop', 'zap', []).message, /It holds no tools\./u)
  assert.match(recordUnknownTool('shop', 'zap', ['read', 'list']).message, /It holds read, list\./u)
})

void test('AC-26: the sample statement tools follow the driver and fall back to postgres', () => {
  const names = (driver?: string): string[] => Object.keys(sampleStatementTools(driver))
  assert.ok(names('mysql').length > 0)
  assert.deepEqual(names('other'), names('postgres'))
  assert.deepEqual(names(), names('postgres'))
})
