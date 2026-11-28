import assert from 'node:assert/strict'
import { execFileSync, spawnSync } from 'node:child_process'
import { createHash, generateKeyPairSync, sign } from 'node:crypto'
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, test } from 'node:test'

const repo = join(import.meta.dirname, '..')
const tool = join(repo, 'scripts', 'deploy-pin.mjs')
const PIN = 'runtime/cmd/deploy/runtime-pin.json'

interface PinFile {
  runtime: { image: string }
  connector: { image: string }
}

interface DeployLine {
  code?: string
  step?: string
  override?: boolean
}
const KEY = 'runtime/cmd/deploy/release-key.pub'
const scratch: string[] = []
after(() => {
  for (const dir of scratch) rmSync(dir, { recursive: true, force: true })
})

const tempDir = (name: string): string => {
  const dir = mkdtempSync(join(tmpdir(), `baori-deploy-pin-${name}-`))
  scratch.push(dir)
  return dir
}

/** A fresh P-256 key pair for one test; the private half is written only outside every repository. */
const keyPair = (): { publicPem: string; privatePath: string; privatePem: string } => {
  const { publicKey, privateKey } = generateKeyPairSync('ec', { namedCurve: 'P-256' })
  const privatePem = privateKey.export({ type: 'pkcs8', format: 'pem' })
  const privatePath = join(tempDir('key'), 'release.key')
  writeFileSync(privatePath, privatePem, { mode: 0o600 })
  return {
    publicPem: publicKey.export({ type: 'spki', format: 'pem' }),
    privatePath,
    privatePem,
  }
}

/** A scratch project root holding the committed release public key and the given key files. */
const projectRoot = (releasePem: string, extra: Record<string, string> = {}): string => {
  const root = tempDir('root')
  for (const [path, text] of Object.entries({ [KEY]: releasePem, [PIN]: '{}', ...extra })) {
    mkdirSync(join(root, path, '..'), { recursive: true })
    writeFileSync(join(root, path), text)
  }
  return root
}

const digestOf = (text: string): string =>
  `sha256:${createHash('sha256').update(text).digest('hex')}`
const runtimeRef = `registry.example.test/baori/runtime@${digestOf('runtime 1')}`
const connectorRef = `registry.example.test/baori/connector@${digestOf('connector 1')}`

const run = (...args: string[]): { status: number | null; stdout: string; stderr: string } =>
  spawnSync(process.execPath, [tool, ...args], {
    encoding: 'utf8',
    env: { PATH: process.env.PATH ?? '' },
  })

/** A signature file as the signed release carries it: base64 ASN.1 DER over the simple-signing payload. */
const signatureFile = (privatePem: string, ref: string): string => {
  const [repository, digest] = ref.split('@')
  const payload = JSON.stringify({
    critical: {
      identity: { 'docker-reference': repository },
      image: { 'docker-manifest-digest': digest },
      type: 'cosign container image signature',
    },
    optional: null,
  })
  const path = join(tempDir('sig'), 'image.sig')
  writeFileSync(path, sign('sha256', Buffer.from(payload), privatePem).toString('base64'))
  return path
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

// @obligation AC-12
void test('AC-12: fill also takes the signatures of the signed release, and refuses a key inside the repository', () => {
  const release = keyPair()
  const root = projectRoot(release.publicPem)
  const signed = run(
    'fill',
    '--root',
    root,
    '--runtime',
    runtimeRef,
    '--connector',
    connectorRef,
    '--runtime-signature',
    signatureFile(release.privatePem, runtimeRef),
    '--connector-signature',
    signatureFile(release.privatePem, connectorRef),
  )
  assert.equal(signed.status, 0, signed.stderr)
  const inside = join(root, 'release.key')
  writeFileSync(inside, release.privatePem)
  const refused = run(
    'fill',
    '--root',
    root,
    '--runtime',
    runtimeRef,
    '--connector',
    connectorRef,
    '--key',
    inside,
  )
  assert.equal(refused.status, 1)
  assert.match(refused.stderr, /inside the repository/)
  assert.ok(!refused.stderr.includes('PRIVATE'), 'the refusal prints no key material')
})

// @obligation AC-13
void test('AC-13: a signature that does not verify against release-key.pub is refused and nothing is written', () => {
  const release = keyPair()
  const other = keyPair()
  const root = projectRoot(release.publicPem)
  const before = readFileSync(join(root, PIN), 'utf8')
  for (const args of [
    ['--key', other.privatePath],
    [
      '--runtime-signature',
      signatureFile(release.privatePem, runtimeRef),
      '--connector-signature',
      signatureFile(other.privatePem, connectorRef),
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
