import assert from 'node:assert/strict'
import {
  cpSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  realpathSync,
  rmSync,
  symlinkSync,
} from 'node:fs'
import { execFileSync } from 'node:child_process'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { after, test } from 'node:test'

import { packed, repository, run } from './connectors/outside-repo.js'

const scratch = realpathSync(mkdtempSync(join(tmpdir(), 'baori-consumer-')))
after(() => {
  rmSync(scratch, { recursive: true, force: true })
})

interface Outcome {
  readonly name: string
  readonly case: string
  readonly threw: boolean
  readonly ok: boolean
  readonly valid?: boolean
  readonly code?: string
}

/** A consumer folder outside this repository with @baori/contract installed from its packed tarball. */
const consumer = (): string => {
  const contract = join(repository, 'packages/contract')
  assert.ok(
    existsSync(join(contract, 'dist/signing/index.js')),
    'packages/contract is not built: run npm run build -w @baori/contract first.',
  )
  const folder = join(scratch, 'integrator')
  const installed = join(folder, 'node_modules/@baori/contract')
  mkdirSync(installed, { recursive: true })
  const tarball = packed(contract, join(scratch, 'packs'))
  execFileSync('tar', ['-xzf', tarball, '-C', installed, '--strip-components=1'])
  const manifest = JSON.parse(readFileSync(join(installed, 'package.json'), 'utf8')) as {
    dependencies?: Record<string, string>
  }
  for (const name of Object.keys(manifest.dependencies ?? {})) {
    const target = join(folder, 'node_modules', name)
    mkdirSync(dirname(target), { recursive: true })
    symlinkSync(realpathSync(join(repository, 'node_modules', name)), target)
  }
  cpSync(
    join(repository, 'test/__fixtures__/contract-consumer/consumer.mjs'),
    join(folder, 'consumer.mjs'),
  )
  return folder
}

// @obligation AC-55
void test('AC-55: an integrator can verify with v1', () => {
  const folder = consumer()
  const ran = run(process.execPath, ['consumer.mjs'], folder)
  assert.equal(ran.status, 0, ran.text)
  const outcomes = JSON.parse(ran.text) as Outcome[]
  assert.equal(outcomes.length, 12)
  for (const one of outcomes) {
    assert.equal(one.threw, false, `${one.name} ${one.case} threw`)
    if (one.case === 'good') {
      assert.ok(
        one.ok && one.valid === true,
        `the signed ${one.name} did not verify against its schema`,
      )
    } else {
      assert.equal(one.ok, false, `${one.name} ${one.case} verified`)
      assert.equal(one.code, one.case, `${one.name} ${one.case} refused with ${String(one.code)}`)
    }
  }
})
