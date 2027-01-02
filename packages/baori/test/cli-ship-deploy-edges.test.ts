import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { CliSeams } from '../src/cli/main.js'
import { payloadOf, signatureOf } from '../src/cli/build/image/simple-signing.js'
import { digest, fresh, inShop, printed, runIn, seamsOf } from './ship/ship-deploy-support.js'

void test('release and deploy refuse a bad flag or a bad signer scope, naming each', () =>
  inShop(async (shop) => {
    const cases: [readonly string[], Partial<CliSeams>, RegExp][] = [
      [['release', '--loud'], {}, /Unknown option '--loud'/],
      [['release', '--sign-key', 'k'], {}, /Unknown option '--sign-key'/],
      [['release', '--sign', 'anyone'], {}, /--sign takes test or strict, and anyone is neither/],
      [['release', '--env', 'Prod!'], {}, /--env takes a lowercase name/],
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

// @obligation UE-17
// @obligation AC-22
void test('UE-17: ship is an unknown command, and deploy refuses --image --payload --signature --rollback as plain unknown options', () =>
  inShop(async (shop) => {
    const cases: [readonly string[], RegExp][] = [
      [
        ['ship'],
        /ship is not a baori command\. Run baori create .*baori --help to see every command\./,
      ],
      ...(['--image', '--payload', '--signature'] as const).map(
        (flag): [readonly string[], RegExp] => [
          ['deploy', '--target', 'server', flag, 'x'],
          new RegExp(`Unknown option '${flag}'`, 'u'),
        ],
      ),
      [['deploy', '--target', 'server', '--rollback'], /Unknown option '--rollback'/u],
    ]
    for (const [args, want] of cases) {
      const sent = fresh()
      const { io, code } = await runIn(shop, args, seamsOf(sent))
      assert.equal(code, 1, args.join(' '))
      const said = printed(io)
      assert.match(said, want)
      assert.doesNotMatch(said, /baori ship|is now baori release/u)
      assert.equal(sent.deploys.length, 0)
    }
    const usage = printed((await runIn(shop, ['deploy', '--loud'], seamsOf(fresh()))).io)
    for (const gone of ['--image', '--payload', '--signature', '--rollback'])
      assert.doesNotMatch(usage, new RegExp(`${gone}(?![a-z])`, 'u'))
    assert.ok(usage.includes('--estimate'))
  }))
