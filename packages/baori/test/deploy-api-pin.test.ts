import assert from 'node:assert/strict'
import { generateKeyPairSync, sign, type KeyObject } from 'node:crypto'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { keyRecordOf, pae } from '@baori/contract/signing'

import { DeploySetUpError, setUpServer, type SetUpOptions } from '../src/deploy.js'
import { checkedRuntime, readShippedPin, type ShippedPin } from '../src/deploy/runtime-pin.js'
import { runSetUp } from '../src/deploy/set-up.js'
import { dropAndHandBack } from '../src/deploy/set-up-runner.js'
import { kit } from './ship/deploy-aws-image-support.js'
import { fakePresence, goRuns, project, runtime, seen } from './ship/first-policy-support.js'
import { address, pin as offered, repository } from './ship/deploy-aws-image-facts.js'

const pair = generateKeyPairSync('ec', { namedCurve: 'prime256v1' })
const other = generateKeyPairSync('ec', { namedCurve: 'prime256v1' })
const pem = (key: KeyObject): string => key.export({ type: 'spki', format: 'pem' })
const lockKey = generateKeyPairSync('ml-dsa-65').privateKey
const lockDates = { generation: 'release-1', validFrom: '2026-01-01T00:00:00Z' }
const records = [
  keyRecordOf('ecdsa-p256-sha256', pair.privateKey, lockDates),
  keyRecordOf('ml-dsa-65', lockKey, lockDates),
]
/** release-key.pub as pin.go reads it: the key records of one release key generation. */
const releaseKeyText = JSON.stringify(records)

/** Baori's two release locks over the payload; the ECDSA lock is made by the given key. */
const locksOf = (payload: Buffer, by: KeyObject): { keyid: string; sig: string }[] => {
  const signed = pae('application/vnd.baori.release.v1+json', payload)
  return [
    { keyid: records[0]?.kid ?? '', sig: sign('sha256', signed, by).toString('base64') },
    { keyid: records[1]?.kid ?? '', sig: sign(null, signed, lockKey).toString('base64') },
  ]
}
const otherDigest = `sha256:${'e'.repeat(64)}`

/** A runtime pin for the image, its simple-signing payload signed by the given private key. */
function pinFor(image: string, by: KeyObject = pair.privateKey, digest?: string): string {
  const [name = '', at = ''] = image.split('@')
  const payload = Buffer.from(
    JSON.stringify({
      critical: {
        identity: { 'docker-reference': name },
        image: { 'docker-manifest-digest': digest ?? at },
        type: 'cosign container image signature',
      },
      optional: null,
    }),
  )
  const der = sign('sha256', payload, { key: by, dsaEncoding: 'der' })
  const runtime = {
    image,
    payload: payload.toString('base64'),
    signature: der.toString('base64'),
    locks: locksOf(payload, by),
  }
  return JSON.stringify({ runtime, connector: { image: '', payload: null, signature: null } })
}

const shipped = (pinText: string, key = releaseKeyText): ShippedPin => ({ pin: pinText, key })
const refusedPin = (run: () => unknown, said: RegExp): void => {
  assert.throws(run, (error: unknown) => {
    assert.ok(error instanceof DeploySetUpError)
    assert.deepEqual([error.code, error.step], ['deploy-pin-mismatch', 'check the runtime pin'])
    assert.match(error.message, said)
    return true
  })
}

// @obligation AC-21
void test('AC-21: a pin signed by the release key passes, and every other pin is refused', () => {
  assert.equal(checkedRuntime(shipped(pinFor(offered))), offered)
  const bundled = JSON.parse(pinFor(offered)) as { runtime: { signature: string } }
  bundled.runtime.signature = Buffer.from(
    JSON.stringify({ messageSignature: { signature: bundled.runtime.signature } }),
  ).toString('base64')
  assert.equal(checkedRuntime(shipped(JSON.stringify(bundled))), offered)
  refusedPin(() => checkedRuntime(shipped(pinFor(offered, other.privateKey))), /release key/u)
  refusedPin(
    () => checkedRuntime(shipped(pinFor(offered, pair.privateKey, otherDigest))),
    /differs from the pin/u,
  )
  refusedPin(() => checkedRuntime(shipped(pinFor(offered), '')), /carries no release key/u)
  refusedPin(() => checkedRuntime(shipped(pinFor(`${repository}:latest`))), /not named by digest/u)
  refusedPin(() => checkedRuntime(shipped('{"runtime":{"image":""}}')), /pins no runtime image/u)
  refusedPin(() => checkedRuntime(shipped('not json')), /not readable/u)
  refusedPin(
    () => checkedRuntime(shipped(pinFor(offered), 'not a key')),
    /not a list of key records/u,
  )
  refusedPin(
    () => checkedRuntime(shipped(pinFor(offered), pem(pair.publicKey))),
    /not a list of key records/u,
  )
  const cosignOnly = JSON.parse(pinFor(offered)) as { runtime: Record<string, unknown> }
  delete cosignOnly.runtime.locks
  refusedPin(
    () => checkedRuntime(shipped(JSON.stringify(cosignOnly))),
    /does not carry both of Baori's release locks/u,
  )
  assert.equal(checkedRuntime(shipped('{"runtime":{"image":""}}', '')), undefined)
})

// @obligation AC-21
void test('AC-21: the shipped pin and key are the ones runtime/cmd/deploy embeds, read from the package itself', () => {
  const runtimeFolder = new URL('../../../runtime/cmd/deploy/', import.meta.url)
  const read = readShippedPin()
  assert.equal(read.pin, readFileSync(new URL('runtime-pin.json', runtimeFolder), 'utf8'))
  assert.equal(read.key, readFileSync(new URL('release-key.pub', runtimeFolder), 'utf8'))
  assert.match(read.pin, /"runtime"/u)
  assert.ok(fileURLToPath(runtimeFolder).length > 0)
})

// @obligation AC-21
void test('AC-21: a runner offering a runtime the pin does not name is refused before any build or install', async () => {
  const k = kit()
  try {
    const options = {
      target: 'aws',
      to: address,
      presenceKey: k.p.keyFile,
      account: '123456789012',
      region: 'eu-west-3',
      signKey: k.keyPath,
      root: k.p.root,
      ...k.seams,
    }
    const { runDeploy, ...rest } = options
    const seams = rest as SetUpOptions
    const runner = runDeploy ?? ((): never => assert.fail('the kit gives a runner'))
    const error = await runSetUp(seams, runner, () =>
      shipped(pinFor(`${repository}@${otherDigest}`)),
    ).catch((e: unknown) => e)
    assert.ok(error instanceof DeploySetUpError)
    assert.match(
      error.message,
      /runner offered a runtime that is not the one runtime-pin\.json names/u,
    )
    assert.deepEqual([k.events.includes('build'), k.events.includes('deploy')], [false, false])
    const broken = await runSetUp(seams, runner, () =>
      shipped(pinFor(offered, other.privateKey)),
    ).catch((e: unknown) => e)
    assert.ok(broken instanceof DeploySetUpError)
    assert.equal(k.events.filter((one) => one === 'print-pin').length, 1)
    const unknown = await setUpServer(
      { ...seams, releaseKey: pem(other.publicKey) } as never,
      runner,
    ).catch((e: unknown) => e)
    assert.ok(unknown instanceof DeploySetUpError)
    assert.equal(unknown.failure, 'unknown-option')
    const passed = await runSetUp(seams, runner, () => shipped(pinFor(offered)))
    assert.equal(passed.kind, 'enrolled')
  } finally {
    k.p.drop()
  }
})

/** A server set-up on fakes whose runner answers --print-pin with the given line and installs on any other call. */
async function serverWith(printed: string | Error): Promise<{ result: unknown; installs: number }> {
  const p = project()
  const saw = seen()
  const installs = goRuns(saw)
  const runner = (args: readonly string[]) => {
    if (!args.includes('--print-pin')) return installs(args)
    if (printed instanceof Error) return Promise.reject(printed)
    return Promise.resolve({ stdout: `${printed}\n`, stderr: '', code: 0 })
  }
  const options: SetUpOptions = {
    ...fakePresence(saw),
    target: 'server',
    to: address,
    presenceKey: p.keyFile,
    root: p.root,
    fetch: runtime(saw, 201),
  }
  try {
    const result = await runSetUp(options, runner, () => shipped(pinFor(offered))).catch(
      (e: unknown) => e,
    )
    return { result, installs: saw.go.length }
  } finally {
    p.drop()
  }
}

const refusedServer = (result: unknown, said: RegExp): void => {
  assert.ok(result instanceof DeploySetUpError)
  assert.deepEqual([result.code, result.step], ['deploy-pin-mismatch', 'check the runtime pin'])
  assert.match(result.message, said)
}

// @obligation AC-21
void test('AC-21: on the server target a runner printing the pinned runtime installs', async () => {
  const { result, installs } = await serverWith(JSON.stringify({ ok: true, pin: offered }))
  assert.equal((result as { kind?: string }).kind, 'enrolled')
  assert.equal(installs, 1)
})

// @obligation AC-21
void test('AC-21: on the server target a runner printing another runtime is refused before the install', async () => {
  const { result, installs } = await serverWith(
    JSON.stringify({ ok: true, pin: `${repository}@${otherDigest}` }),
  )
  refusedServer(result, /runner offered a runtime that is not the one runtime-pin\.json names/u)
  assert.equal(installs, 0)
})

// @obligation AC-21
void test('AC-21: on the server target an unreadable, pinless or missing --print-pin answer is refused before the install', async () => {
  for (const printed of ['not json', '{"ok":true}', '{"ok":false,"pin":"x"}', new Error('gone')]) {
    const { result, installs } = await serverWith(printed)
    refusedServer(result, /--print-pin|did not print the runtime pin/u)
    assert.equal(installs, 0)
  }
})

// @obligation AC-18
void test('AC-18: an interrupt during a library set-up drops the temporary files and hands the signal back, with no exit', () => {
  const dropped: string[] = []
  const callers = (): void => {
    dropped.push('caller')
  }
  process.on('SIGINT', callers)
  try {
    const stop = dropAndHandBack(() => dropped.push('files'))
    process.emit('SIGINT', 'SIGINT')
    assert.deepEqual(dropped.toSorted(), ['caller', 'files'])
    stop()
    process.emit('SIGINT', 'SIGINT')
    assert.deepEqual(dropped.toSorted(), ['caller', 'caller', 'files'])
  } finally {
    process.off('SIGINT', callers)
  }
})
