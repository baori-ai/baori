import assert from 'node:assert/strict'
import { generateKeyPairSync } from 'node:crypto'
import { existsSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { releaseCommand } from '../src/cli/release/release-command.js'
import { releaseFlagsOf } from '../src/cli/release/release-flags.js'
import type { CiCommand } from '../src/release/ci/oidc.js'
import { releaseLocksFile } from '../src/release/ci/release-locks.js'
import { keep } from './cli-support.js'
import { commandSeams, shopProject } from './release/release-projects.js'
import { testKey } from './release/release-support.js'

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
