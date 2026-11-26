import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { CliSeams } from '../src/cli/main.js'
import { payloadOf, signatureOf } from '../src/cli/ship/simple-signing.js'
import {
  digest,
  fresh,
  goAnswers,
  inShop,
  printed,
  runIn,
  seamsOf,
} from './ship/ship-deploy-support.js'

void test('deploy --rollback prints where it went and what it kept', () =>
  inShop(async (shop) => {
    const sent = fresh()
    const answer = JSON.stringify({ ok: true, step: 'rollback', digest, kept: ['sha256:old'] })
    const { io, code } = await runIn(
      shop,
      ['deploy', '--target', 'server', '--key', shop.trusted, '--rollback', '--state', 's.json'],
      seamsOf(sent, { runDeploy: goAnswers(sent, answer), env: undefined }),
    )
    assert.equal(code, 0)
    assert.deepEqual(io.lines, [
      `rolled back to ${digest} on server for production`,
      'kept for pinned runs: sha256:old',
    ])
  }))

void test('ship and deploy refuse a bad flag or a bad signer scope, naming each', () =>
  inShop(async (shop) => {
    const cases: [readonly string[], Partial<CliSeams>, RegExp][] = [
      [['ship', '--loud'], {}, /Unknown option '--loud'/],
      [['ship', '--sign-key', 'k'], {}, /Unknown option '--sign-key'/],
      [['ship', '--sign', 'anyone'], {}, /--sign takes test or strict, and anyone is neither/],
      [['deploy', 'extra'], {}, /Run baori deploy/],
    ]
    for (const [args, more, want] of cases) {
      const { io, code } = await runIn(shop, args, seamsOf(fresh(), more))
      assert.equal(code, 1)
      assert.match(printed(io), want)
    }
    assert.equal(signatureOf(JSON.stringify({ messageSignature: { signature: 'c2ln' } })), 'c2ln')
    assert.match(payloadOf('r', digest), /"docker-manifest-digest":"sha256:ab/)
    assert.throws(() => signatureOf('not json'), /not JSON/)
    assert.throws(() => signatureOf('{}'), /holds no signature/)
  }))
