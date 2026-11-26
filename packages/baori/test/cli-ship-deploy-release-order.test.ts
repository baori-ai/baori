import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { envelopeOfBundle } from '@baori/contract/signing'

import { runRelease } from '../src/release/run-release.js'
import { emailScanner, kitCases, passing } from './release/release-support.js'
import { runIn, scratchProject } from './release/release-projects.js'

// @obligation AC-45
void test('AC-45: the steps run gate, build, projection, C8, sign, write, check, and release.json is the signed payload', async () => {
  const scratch = scratchProject()
  try {
    const seen: string[] = []
    const mark = (step: string): void => {
      if (seen.at(-1) !== step) seen.push(step)
    }
    const run = runIn(scratch, {
      trace: mark,
      gate: () => {
        mark('gate seam')
        return Promise.resolve(passing)
      },
      build: () => {
        mark('build seam')
        return Promise.resolve({ plans: kitCases()[0]?.plans ?? [], maxImageMb: undefined })
      },
      scanner: (text) => {
        mark('scanner seam')
        return emailScanner(text)
      },
      signer: () => {
        mark('signer seam')
        return Promise.resolve(scratch.key.signer)
      },
    })
    const released = await runRelease(run)
    assert.deepEqual(seen, [
      'gate',
      'gate seam',
      'build',
      'build seam',
      'projection',
      'c8',
      'scanner seam',
      'sign',
      'signer seam',
      'write',
      'check',
    ])
    const payload = readFileSync(join(released.folder, 'release.json'))
    const envelope = envelopeOfBundle(readFileSync(join(released.folder, 'release.sigstore.json')))
    assert.deepEqual(Buffer.from(envelope.payload, 'base64'), payload)
  } finally {
    scratch.drop()
  }
})
