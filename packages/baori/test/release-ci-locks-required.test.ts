import assert from 'node:assert/strict'
import { generateKeyPairSync } from 'node:crypto'
import { existsSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { loadTrustedRoot } from '@baori/contract/signing'

import { releaseCommand } from '../src/cli/release/release-command.js'
import { releaseFlagsOf } from '../src/cli/release/release-flags.js'
import type { CiCommand } from '../src/release/ci/oidc.js'
import { releaseLocksFile } from '../src/release/ci/release-locks.js'
import { keep } from './cli-support.js'
import { der, fakeSigstore, pkcs8, recorded, type FakeOptions } from './release/keyless-fakes.js'
import { commandSeams, shopProject } from './release/release-projects.js'
import { testKey, withReleaseLocks } from './release/release-support.js'

const noFetch: typeof fetch = () => Promise.reject(new Error('no fetch was expected'))
const noCommand: CiCommand = () => Promise.reject(new Error('no command was expected'))

// @obligation AC-69
void test('AC-69: baori release --ci refuses with one sentence naming the secret and its doc page when BAORI_RELEASE_LOCK_KEYS is missing', async () => {
  const project = shopProject(testKey('ec'))
  const ciKey = generateKeyPairSync('ec', { namedCurve: 'prime256v1' }).privateKey.export({
    type: 'pkcs8',
    format: 'pem',
  })
  const io = keep(project.root)
  try {
    for (const missing of [undefined, '  ']) {
      const env = {
        CIRCLECI: 'true',
        BAORI_CI_SIGNING_KEY: ciKey,
        BAORI_RELEASE_LOCK_KEYS: missing,
      }
      const code = await releaseCommand(releaseFlagsOf(['--ci']), io, {
        ...commandSeams(project),
        env: (name) => env[name as keyof typeof env],
        fetch: noFetch,
        keyless: { command: noCommand },
      })
      assert.notEqual(code, 0)
    }
    assert.match(
      io.lines.join('\n'),
      /BAORI_RELEASE_LOCK_KEYS is not set, so add it to this job .* as docs\/modules\/guard\/features\/cryptojob\/api\.md describes/u,
    )
    assert.equal(existsSync(join(project.root, '.baori/ship/1')), false)
  } finally {
    project.drop()
  }
})

const github: Record<string, string> = {
  GITHUB_ACTIONS: 'true',
  ACTIONS_ID_TOKEN_REQUEST_URL: 'https://token.actions.fake.test/token?api-version=2.0',
  ACTIONS_ID_TOKEN_REQUEST_TOKEN: 'request-token',
}

/** One baori release --ci with no lock secret set; gives the exit code and its one line. */
async function withoutLocks(env: Record<string, string>) {
  const project = shopProject(testKey('ec'))
  const io = keep(project.root)
  try {
    const code = await releaseCommand(releaseFlagsOf(['--ci']), io, {
      ...commandSeams(project),
      env: (name) => env[name],
      fetch: noFetch,
      keyless: { command: noCommand },
    })
    const line = JSON.parse(io.lines[0] ?? '') as Record<string, unknown>
    const folder = join(project.root, '.baori/ship/1')
    return {
      code,
      line,
      released: existsSync(folder),
      locks: existsSync(join(folder, releaseLocksFile)),
    }
  } finally {
    project.drop()
  }
}

// @obligation AC-9
void test('AC-9: a CI release signed by the stored test key writes no locks, so it goes on with no lock secret', async () => {
  const { code, line, released, locks } = await withoutLocks({})
  assert.equal(code, 0, JSON.stringify(line))
  assert.equal(line.signer, 'test-key')
  assert.deepEqual([released, locks], [true, false])
})

// @obligation AC-9
void test('AC-9: the keyless and stored-key roads write the locks, so each asks for the missing secret by name first', async () => {
  const key = generateKeyPairSync('ec', { namedCurve: 'prime256v1' }).privateKey
  const pem = key.export({ type: 'pkcs8', format: 'pem' })
  for (const env of [github, { CIRCLECI: 'true', BAORI_CI_SIGNING_KEY: pem }]) {
    const { code, line, released } = await withoutLocks(env)
    assert.equal(code, 1)
    assert.equal(line.code, 'release-sign-failed')
    assert.match(String(line.message), /BAORI_RELEASE_LOCK_KEYS is not set/u)
    assert.equal(released, false)
  }
})

const workflow = 'acme/refund-helper/.github/workflows/release.yml@refs/heads/main'
const noLocks =
  'This release is signed with a test key, so it has no locks and no release.locks.json.'

/** Pins the one GitHub workflow the recorded certificate names in the project's trust policy. */
function pinGithub(root: string): void {
  const file = join(root, '.baori/trust/trust-policy.json')
  const policy = JSON.parse(readFileSync(file, 'utf8')) as Record<string, unknown>
  const identity = {
    signing: 'keyless',
    scope: ['test'],
    label: 'ci',
    added_at: '2026-11-01T00:00:00Z',
    provider: 'github',
    issuer: 'https://token.actions.githubusercontent.com',
    claims: {
      repository_id: '495574555',
      repository_owner_id: '71096353',
      job_workflow_ref: workflow,
    },
  }
  writeFileSync(file, JSON.stringify({ ...policy, ci_identities: [identity] }))
}

const trustedRoot = () => {
  const loaded = loadTrustedRoot(der(recorded.root))
  assert.ok(loaded.ok)
  return loaded.root
}

/** One baori release --ci against a fake Sigstore, with the lock secret set or not; gives its output and its files. */
async function ciRelease(env: Record<string, string>, options: FakeOptions, secret = true) {
  const project = shopProject(testKey('ec'))
  pinGithub(project.root)
  const fake = fakeSigstore(options)
  const read = (name: string): string | undefined => env[name]
  const io = keep(project.root)
  try {
    const code = await releaseCommand(releaseFlagsOf(['--ci']), io, {
      ...commandSeams(project),
      env: secret ? withReleaseLocks(read) : read,
      fetch: fake.fetch,
      keyless: {
        net: { fetch: fake.fetch, now: () => 0, sleep: () => Promise.resolve() },
        key: pkcs8(recorded.fakeSignerPkcs8),
        shippedRoot: trustedRoot,
        command: noCommand,
      },
    })
    const folder = join(project.root, '.baori/ship/1')
    return {
      code,
      lines: io.lines,
      line: JSON.parse(io.lines[0] ?? '') as Record<string, unknown>,
      calls: fake.calls,
      released: existsSync(folder),
      locks: existsSync(join(folder, releaseLocksFile)),
    }
  } finally {
    project.drop()
  }
}

void test('AC-38: a test-key release with the lock secret set writes no locks and its one line says so', async () => {
  const { code, lines, line, released, locks } = await ciRelease({}, { leaf: 'github' })
  assert.equal(code, 0, lines.join('\n'))
  assert.equal(lines.length, 1)
  assert.deepEqual([line.signer, line.locks, line.locks_note], ['test-key', 'none', noLocks])
  assert.deepEqual([released, locks], [true, false])
})

void test('AC-39: a Sigstore outage that falls back to the test key says it has no locks and why that key signed', async () => {
  const down: FakeOptions = { leaf: 'github', fulcio: [503, 503, 503] }
  const { code, lines, line, released, locks } = await ciRelease(github, down)
  assert.equal(code, 0, lines.join('\n'))
  assert.deepEqual([line.fallback, line.reason], ['test-key', 'Fulcio answered 503'])
  assert.deepEqual([line.locks, line.locks_note], ['none', noLocks])
  assert.deepEqual([released, locks], [true, false])
})

void test('AC-40: a keyless and a stored-key release still write the locks, and their lines keep their words', async () => {
  const key = generateKeyPairSync('ec', { namedCurve: 'prime256v1' }).privateKey
  const pem = key.export({ type: 'pkcs8', format: 'pem' })
  const before = ['ok', 'environment', 'release', 'digest', 'written', 'signer']
  const cases: [Record<string, string>, string, string[]][] = [
    [github, 'keyless', ['identity']],
    [{ CIRCLECI: 'true', BAORI_CI_SIGNING_KEY: pem }, 'stored-key', ['keyid', 'reason']],
  ]
  for (const [env, signer, own] of cases) {
    const { code, lines, line, locks } = await ciRelease(env, { leaf: 'github' })
    assert.equal(code, 0, lines.join('\n'))
    assert.equal(line.signer, signer)
    assert.deepEqual(Object.keys(line), [...before, ...own])
    assert.equal(locks, true)
  }
})

void test('AC-41: a pinned keyless CI with no lock secret is refused by its name before Sigstore is tried', async () => {
  const down: FakeOptions = { leaf: 'github', fulcio: [503, 503, 503] }
  const { code, line, calls, released } = await ciRelease(github, down, false)
  assert.equal(code, 1)
  assert.match(String(line.message), /BAORI_RELEASE_LOCK_KEYS is not set/u)
  assert.deepEqual(calls, [])
  assert.equal(released, false)
})
