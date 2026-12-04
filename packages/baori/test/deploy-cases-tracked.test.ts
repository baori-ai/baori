import assert from 'node:assert/strict'
import { tmpdir } from 'node:os'
import { test } from 'node:test'

import { deployCommand } from '../src/cli/deploy/deploy-command.js'
import { deployFlagsOf } from '../src/cli/deploy/deploy-flags.js'
import type { Git } from '../src/release/source/git.js'
import { keep } from './cli-support.js'

const tracked = (files: readonly string[]): Git => ({
  commit: () => 'a'.repeat(40),
  dirty: () => false,
  files: () => files,
  authors: () => [],
  remote: () => undefined,
})

// @obligation AC-1806
void test('AC-1806: baori deploy refuses a tracked path under .baori/cases/ before it sets anything up', async () => {
  let ran = false
  await assert.rejects(
    deployCommand(
      deployFlagsOf(['--target', 'server', '--to', 'https://runtime.example']),
      keep(tmpdir()),
      {
        git: tracked(['package-lock.json', '.baori/cases/C-1.yaml']),
        runDeploy: () => {
          ran = true
          throw new Error('deploy ran')
        },
      },
    ),
    (error: Error & { code?: string }) =>
      error.code === 'release-input-broken' &&
      error.message.includes('git rm --cached .baori/cases/C-1.yaml'),
  )
  assert.equal(ran, false)
})
