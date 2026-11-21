import assert from 'node:assert/strict'
import { createServer, type IncomingMessage, type ServerResponse } from 'node:http'
import type { AddressInfo } from 'node:net'
import { test } from 'node:test'

import type { CliSeams } from '../src/cli/main.js'
import { egretHandOver, type Release } from '../src/cli/ship/hand-over.js'
import { payloadOf, signatureOf } from '../src/cli/ship/simple-signing.js'
import {
  digest,
  egretKey,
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

void test('ship and deploy refuse with no sign key, no Egret, a bad flag or a broken bundle, naming each', () =>
  inShop(async (shop) => {
    const onlyUrl = (name: string): string | undefined =>
      name === 'BAORI_EGRET_URL' ? 'https://e.test' : undefined
    const cases: [readonly string[], Partial<CliSeams>, RegExp][] = [
      [['ship'], {}, /no --sign-key was given/],
      [
        ['ship', '--sign-key', 'k'],
        { env: () => undefined },
        /BAORI_EGRET_URL or BAORI_EGRET_KEY is not set/,
      ],
      [['ship', '--sign-key', 'k'], { env: onlyUrl }, /is not set/],
      [['ship', '--sign-key', 'k'], { env: undefined }, /is not set/],
      [['ship', '--loud'], {}, /Unknown option '--loud'/],
      [['deploy', 'extra'], {}, /Run baori deploy/],
      [
        ['ship', '--sign-key', 'k', '--dry-run'],
        { signImage: () => Promise.resolve('not json') },
        /not JSON/,
      ],
      [
        ['ship', '--sign-key', 'k', '--dry-run'],
        { signImage: () => Promise.resolve('{}') },
        /holds no signature/,
      ],
      [
        ['ship', '--sign-key', 'k', '--dry-run'],
        { buildImage: () => Promise.reject(new Error('docker down')) },
        /step "build the image": docker down/,
      ],
    ]
    for (const [args, more, want] of cases) {
      const { io, code } = await runIn(shop, args, seamsOf(fresh(), more))
      assert.equal(code, 1)
      assert.match(printed(io), want)
    }
    assert.equal(signatureOf(JSON.stringify({ messageSignature: { signature: 'c2ln' } })), 'c2ln')
    assert.match(payloadOf('r', digest), /"docker-manifest-digest":"sha256:ab/)
  }))

interface Seen {
  readonly auth: string | undefined
  readonly idempotency: string | string[] | undefined
  readonly body: string
}

function egretStandIn(seen: Seen[]) {
  return createServer((request: IncomingMessage, response: ServerResponse) => {
    const chunks: Buffer[] = []
    request.on('data', (chunk: Buffer) => chunks.push(chunk))
    request.on('end', () => {
      const body = Buffer.concat(chunks).toString()
      seen.push({
        auth: request.headers.authorization,
        idempotency: request.headers['idempotency-key'],
        body,
      })
      response.writeHead(body.includes('refuse') ? 409 : 202).end()
    })
  })
}

void test('the real hand-over posts the release with the key only as a header', async () => {
  const seen: Seen[] = []
  const server = egretStandIn(seen)
  await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve))
  const url = `http://127.0.0.1:${String((server.address() as AddressInfo).port)}`
  const release = { idempotency_key: 'staging:x', environment: 'staging' } as unknown as Release
  try {
    await egretHandOver({ url, key: egretKey, release })
    await assert.rejects(
      egretHandOver({ url, key: egretKey, release: { ...release, environment: 'refuse' } }),
      /Egret answered 409/,
    )
  } finally {
    server.close()
  }
  assert.equal(seen[0]?.auth, `Bearer ${egretKey}`)
  assert.equal(seen[0].idempotency, 'staging:x')
  assert.ok(!seen[0].body.includes(egretKey))
})
