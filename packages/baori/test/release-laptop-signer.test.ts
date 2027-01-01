/**
 * baori release with the signer the CLI itself makes on this laptop, never a stand-in: a test key the trust policy
 * does not list yet, and a trust policy whose public key is not a key.
 */
import assert from 'node:assert/strict'
import { existsSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import type { Io } from '../src/cli/io.js'
import { main, type CliSeams } from '../src/cli/main.js'
import { released } from '../src/cli/release/release-seams.js'
import { keep } from './cli-support.js'
import { commandSeams, shopProject, type Scratch } from './release/release-projects.js'
import { testKey } from './release/release-support.js'

/** The command seams with the signer the CLI itself makes, over a home folder of the test's own. */
function realSignerSeams(project: Scratch, io: Io): CliSeams {
  const seams = commandSeams(project)
  const { release } = released({ buildGuard: seams.buildGuard }, io)
  return { ...seams, release: { ...seams.release, signer: release.signer } }
}

/** Runs baori release in a project with this laptop's own test key, kept in a scratch config folder. */
async function releasedHere(project: Scratch): Promise<{ code: number; said: string }> {
  const config = mkdtempSync(join(tmpdir(), 'baori-config-'))
  const before = process.env.XDG_CONFIG_HOME
  process.env.XDG_CONFIG_HOME = config
  const io = keep(project.root)
  try {
    const code = await main(['release'], io, realSignerSeams(project, io))
    return { code, said: [...io.lines, ...io.errors].join('\n') }
  } finally {
    if (before === undefined) delete process.env.XDG_CONFIG_HOME
    else process.env.XDG_CONFIG_HOME = before
    rmSync(config, { recursive: true, force: true })
  }
}

// @obligation AC-8
void test('AC-8: the signer the CLI makes releases with a test key the trust policy does not list, and says so', async () => {
  const project = shopProject(testKey('ec'))
  try {
    const { code, said } = await releasedHere(project)
    assert.equal(code, 0, said)
    assert.match(said, /does not list, so it is checked against that key alone/u)
    assert.ok(existsSync(join(project.root, '.baori/ship/1/release.sigstore.json')))
  } finally {
    project.drop()
  }
})

// @obligation AC-8
void test('AC-8: a public key in the trust policy file that is not a key is refused by file name, with no stack trace', async () => {
  const project = shopProject(testKey('ec'))
  try {
    const file = join(project.root, '.baori/trust/trust-policy.json')
    const policy = JSON.parse(readFileSync(file, 'utf8')) as { keys: { public_key: string }[] }
    for (const key of policy.keys) key.public_key = Buffer.from('not a key').toString('base64')
    writeFileSync(file, JSON.stringify(policy))
    const { code, said } = await releasedHere(project)
    assert.equal(code, 1)
    assert.match(
      said,
      /\.baori\/trust\/trust-policy\.json cannot be read: the public key of sha256:[0-9a-f]{64} is not a key\. Restore or rewrite/u,
    )
    assert.doesNotMatch(said, /\n\s+at |node:internal/u)
    assert.equal(existsSync(join(project.root, '.baori/ship/1')), false)
  } finally {
    project.drop()
  }
})
