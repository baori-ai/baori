import assert from 'node:assert/strict'
import { execFileSync, spawnSync } from 'node:child_process'
import { readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import {
  connectorRef,
  digestOf,
  keyPair,
  KEY,
  locksFile,
  PIN,
  projectRoot,
  repo,
  run,
  runtimeRef,
  signatureFile,
  tempDir,
} from './deploy-clouds/pin-support.js'

interface PinFile {
  runtime: { image: string }
  connector: { image: string }
}

interface DeployLine {
  code?: string
  step?: string
  override?: boolean
}

const goTest = (env: Record<string, string>): ReturnType<typeof spawnSync> =>
  spawnSync(
    'go',
    ['test', '-count=1', '-v', '-run', '^TestAC12APinFilledByTheToolVerifies$', './cmd/deploy/'],
    {
      cwd: join(repo, 'runtime'),
      encoding: 'utf8',
      env: { ...process.env, NODE_OPTIONS: '', ...env },
    },
  )

// @obligation AC-12 PI-04
void test('AC-12: fill with a per-test key writes a pin the deploy test build verifies, and one changed byte fails', () => {
  const release = keyPair()
  const root = projectRoot(release.publicPem)
  const filled = run(
    'fill',
    '--root',
    root,
    '--runtime',
    runtimeRef,
    '--connector',
    connectorRef,
    '--key',
    release.privatePath,
    '--locks-key',
    release.locksPath,
  )
  assert.equal(filled.status, 0, filled.stderr)
  const pin = JSON.parse(readFileSync(join(root, PIN), 'utf8')) as PinFile
  assert.equal(pin.runtime.image, runtimeRef)
  assert.equal(pin.connector.image, connectorRef)
  assert.ok(!JSON.stringify(pin).includes('PRIVATE'), 'the pin holds no key material')
  const go = goTest({
    BAORI_TEST_FILLED_PIN: join(root, PIN),
    BAORI_TEST_FILLED_KEY: join(root, KEY),
  })
  assert.equal(go.status, 0, `${String(go.stdout)}${String(go.stderr)}`)
  assert.match(String(go.stdout), /deploying the pin the fill verb wrote/)
})

// @obligation AC-13
void test('AC-13: a signature that does not verify against release-key.pub is refused and nothing is written', async () => {
  const release = keyPair()
  const other = keyPair()
  const root = projectRoot(release.publicPem)
  const before = readFileSync(join(root, PIN), 'utf8')
  for (const args of [
    ['--key', other.privatePath, '--locks-key', release.locksPath],
    [
      '--runtime-signature',
      signatureFile(release.privatePem, runtimeRef),
      '--connector-signature',
      signatureFile(other.privatePem, connectorRef),
      '--runtime-locks',
      await locksFile(release, runtimeRef),
      '--connector-locks',
      await locksFile(release, connectorRef),
    ],
  ]) {
    const refused = run(
      'fill',
      '--root',
      root,
      '--runtime',
      runtimeRef,
      '--connector',
      connectorRef,
      ...args,
    )
    assert.equal(refused.status, 1)
    assert.match(
      refused.stderr,
      /does not verify against runtime\/cmd\/deploy\/release-key\.pub\. Nothing was written/,
    )
    assert.equal(readFileSync(join(root, PIN), 'utf8'), before)
  }
})

// @obligation AC-14
void test('AC-14: check names every empty pin field and empty public key file, and passes once all are filled', () => {
  const empty = projectRoot('', {
    'runtime/internal/learning/licence/keys.json': '{"keys":{"momo":{"public_key":""}}}',
  })
  const failed = run('check', '--root', empty, '--scan', 'off')
  assert.equal(failed.status, 1)
  for (const field of [
    'runtime.image',
    'runtime.payload',
    'runtime.signature',
    'runtime.locks',
    'connector.signature',
  ])
    assert.match(
      failed.stderr,
      new RegExp(`runtime-pin\\.json ${field.replace('.', '\\.')} is empty`),
    )
  assert.match(failed.stderr, /release-key\.pub is empty/)
  assert.match(failed.stderr, /docs-key\.pub is empty/)
  assert.match(failed.stderr, /keys\.json keys\.momo\.public_key is empty/)
  const release = keyPair()
  const full = projectRoot(release.publicPem, {
    'packages/mcp/src/docs/docs-key.pub': release.publicPem,
    'runtime/internal/learning/licence/keys.json': JSON.stringify({
      keys: { momo: { public_key: release.publicPem } },
    }),
  })
  run(
    'fill',
    '--root',
    full,
    '--runtime',
    runtimeRef,
    '--connector',
    connectorRef,
    '--key',
    release.privatePath,
    '--locks-key',
    release.locksPath,
  )
  const passed = run(
    'check',
    '--root',
    full,
    '--scan',
    'off',
    '--runtime-digest',
    runtimeRef.split('@')[1] ?? '',
  )
  assert.equal(passed.status, 0, passed.stderr)
  const stale = run(
    'check',
    '--root',
    full,
    '--scan',
    'off',
    '--connector-digest',
    digestOf('connector 2'),
  )
  assert.match(stale.stderr, /connector digest is not the published/)
})

// @obligation AC-14
void test('AC-14: the shipped pin and release key are empty, so check stops a publish today', () => {
  const shipped = run('check', '--scan', 'off')
  assert.equal(shipped.status, 1)
  assert.match(shipped.stderr, /runtime-pin\.json runtime\.image is empty/)
  assert.match(shipped.stderr, /release-key\.pub is empty/)
})

const header = (kind: string): string => `${'-'.repeat(5)}BEGIN ${kind}${'-'.repeat(5)}`

// @obligation AC-15
void test('AC-15: no tracked file holds a PEM private block or private key header', () => {
  const real = run('check')
  assert.doesNotMatch(real.stderr, /holds a private key block/)
  const planted = projectRoot('')
  execFileSync('git', ['init', '--quiet'], { cwd: planted })
  writeFileSync(join(planted, 'leak.txt'), `${header('EC PRIVATE KEY')}\nabc\n`)
  writeFileSync(join(planted, 'plain.txt'), `${header('PRIVATE KEY')}\n`)
  execFileSync('git', ['add', '.'], { cwd: planted })
  const caught = run('check', '--root', planted)
  assert.match(caught.stderr, /leak\.txt holds a private key block/)
  assert.match(caught.stderr, /plain\.txt holds a private key block/)
})

const buildDeploy = (tags: string[]): string => {
  const out = join(tempDir('bin'), 'deploy')
  execFileSync('go', ['build', ...tags, '-o', out, './cmd/deploy'], {
    cwd: join(repo, 'runtime'),
    env: { ...process.env, NODE_OPTIONS: '' },
  })
  return out
}

// @obligation AC-16
void test('AC-16: a shipped deploy build ignores BAORI_DEPLOY_PIN_FILE and BAORI_DEPLOY_PIN_KEY_FILE', () => {
  const release = keyPair()
  const root = projectRoot(release.publicPem)
  run(
    'fill',
    '--root',
    root,
    '--runtime',
    runtimeRef,
    '--connector',
    connectorRef,
    '--key',
    release.privatePath,
    '--locks-key',
    release.locksPath,
  )
  const env = {
    PATH: process.env.PATH ?? '',
    BAORI_DEPLOY_PIN_FILE: join(root, PIN),
    BAORI_DEPLOY_PIN_KEY_FILE: join(root, KEY),
    BAORI_DOCKER_SOCKET: join(root, 'no-docker.sock'),
  }
  const args = ['--target', 'server', '--state', join(root, 'state.json')]
  const shipped = spawnSync(buildDeploy([]), args, { encoding: 'utf8', env })
  const result = JSON.parse(shipped.stdout) as DeployLine
  assert.equal(result.code, 'deploy-key-unset')
  assert.equal(result.override, undefined)
  assert.doesNotMatch(shipped.stderr, /test override/)
  const tagged = spawnSync(buildDeploy(['-tags', 'deploytest']), args, { encoding: 'utf8', env })
  const read = JSON.parse(tagged.stdout) as DeployLine
  assert.notEqual(read.code, 'deploy-key-unset')
  assert.notEqual(read.step, 'check the runtime pin')
  assert.equal(read.override, true)
})
