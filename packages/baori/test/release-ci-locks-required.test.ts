import assert from 'node:assert/strict'
import { generateKeyPairSync } from 'node:crypto'
import { existsSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { releaseCommand } from '../src/cli/release/release-command.js'
import { releaseFlagsOf } from '../src/cli/release/release-flags.js'
import type { CiCommand } from '../src/release/ci/oidc.js'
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
