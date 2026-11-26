import assert from 'node:assert/strict'
import { execFileSync, spawnSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { gunzipSync } from 'node:zlib'

const script = fileURLToPath(new URL('../../../scripts/contract-pack.mjs', import.meta.url))

interface Pins {
  version: string
  tag: string
  packages: Record<string, { version: string; file: string; sha256: string }>
}

const write = (root: string, path: string, text: string): void => {
  mkdirSync(join(root, path, '..'), { recursive: true })
  writeFileSync(join(root, path), text)
}

const fixture = (): string => {
  const root = mkdtempSync(join(tmpdir(), 'baori-pack-'))
  const manifest = (name: string, files: string[]): string =>
    JSON.stringify({ name, version: '0.1.0', files })
  write(root, 'packages/contract/package.json', manifest('@baori/contract', ['dist', 'schema']))
  write(root, 'packages/contract/README.md', '# contract\n')
  write(root, 'packages/contract/dist/index.js', 'export const a = 1\n')
  write(root, 'packages/contract/dist/z/deep.js', 'export const z = 1\n')
  write(root, 'packages/contract/dist/x.tsbuildinfo', '{}')
  write(root, 'packages/contract/schema/plan.json', '{}\n')
  // These tests hold the launch rules (contract-v<version>); test/contract-pack-rc.test.ts holds the pre-launch ones.
  write(
    root,
    'packages/contract/src/pinning/schema-versions.ts',
    'export const PRE_LAUNCH = false as boolean\n',
  )
  write(root, 'packages/signer/package.json', manifest('@baori/signer', ['dist']))
  write(root, 'packages/signer/dist/index.js', 'export const s = 1\n')
  write(root, 'packages/view/package.json', manifest('@baori/view', ['static']))
  write(root, 'packages/view/static/index.html', '<!doctype html>\n')
  write(root, 'packages/tokens/package.json', manifest('@baori/tokens', ['src']))
  write(root, 'packages/tokens/src/tokens.css', ':root { --space-1: 0.25rem; }\n')
  return root
}

const run = (
  root: string,
  ...args: string[]
): { status: number | null; out: string; err: string } => {
  const result = spawnSync(process.execPath, [script, '--root', root, ...args], {
    encoding: 'utf8',
  })
  return { status: result.status, out: result.stdout, err: result.stderr }
}

const pinsIn = (out: string): Pins =>
  JSON.parse(readFileSync(join(out, 'pins.json'), 'utf8')) as Pins
const sha = (path: string): string => createHash('sha256').update(readFileSync(path)).digest('hex')

const entries = (tgz: string): { names: string[]; mtimes: number[] } => {
  const tar = gunzipSync(readFileSync(tgz))
  const names: string[] = []
  const mtimes: number[] = []
  for (let at = 0; at + 512 <= tar.length;) {
    const name = tar.toString('utf8', at, at + 100).replace(/\0.*$/s, '')
    if (name === '') break
    const prefix = tar.toString('utf8', at + 345, at + 500).replace(/\0.*$/s, '')
    names.push(prefix === '' ? name : `${prefix}/${name}`)
    mtimes.push(Number.parseInt(tar.toString('ascii', at + 136, at + 147), 8))
    const size = Number.parseInt(tar.toString('ascii', at + 124, at + 135), 8)
    at += 512 + Math.ceil(size / 512) * 512
  }
  return { names, mtimes }
}

// @obligation AC-44
void test('AC-44: contract:pack packs twice and compares: identical sha256 values that equal pins.json', () => {
  const root = fixture()
  try {
    const [one, two] = [join(root, 'one'), join(root, 'two')]
    assert.equal(run(root, '--out', one).status, 0)
    assert.equal(run(root, '--out', two).status, 0)
    const pins = pinsIn(one)
    assert.deepEqual(pins, pinsIn(two))
    assert.equal(pins.tag, 'contract-v0.1.0')
    assert.deepEqual(Object.keys(pins.packages), [
      '@baori/contract',
      '@baori/signer',
      '@baori/view',
      '@baori/tokens',
    ])
    for (const pin of Object.values(pins.packages)) {
      assert.equal(sha(join(one, pin.file)), pin.sha256, pin.file)
      assert.equal(
        readFileSync(join(one, `${pin.file}.sha256`), 'utf8'),
        `${pin.sha256}  ${pin.file}\n`,
      )
      assert.equal(sha(join(two, pin.file)), pin.sha256, pin.file)
    }
    const { names, mtimes } = entries(join(one, 'baori-contract-0.1.0.tgz'))
    assert.deepEqual(names, [
      'package/README.md',
      'package/dist/index.js',
      'package/dist/z/deep.js',
      'package/package.json',
      'package/schema/plan.json',
    ])
    assert.deepEqual(new Set(mtimes), new Set([499162500]))
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})

// @obligation AC-44
void test('AC-44: --check passes on unchanged sources and fails once a source changes', () => {
  const root = fixture()
  try {
    const out = join(root, 'out')
    assert.equal(run(root, '--out', out).status, 0)
    assert.equal(run(root, '--out', out, '--check').status, 0)
    write(root, 'packages/tokens/src/tokens.css', ':root { --space-1: 1rem; }\n')
    const changed = run(root, '--out', out, '--check')
    assert.equal(changed.status, 1)
    assert.match(changed.err, /baori-tokens-0\.1\.0\.tgz: sha256 \w+ differs from pins\.json/)
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})

// @obligation AC-46
void test('AC-46: contract:pack refuses overwrite of a changed tarball and of an existing tag at another commit', () => {
  const root = fixture()
  try {
    const out = join(root, 'out')
    assert.equal(run(root, '--out', out).status, 0)
    write(root, 'packages/view/static/index.html', '<!doctype html><p>changed</p>\n')
    const again = run(root, '--out', out)
    assert.equal(again.status, 1)
    assert.match(
      again.err,
      /baori-view-0\.1\.0\.tgz exists with other content: refusing to overwrite/,
    )
    const git = (...args: string[]): string =>
      execFileSync('git', ['-C', root, ...args], { encoding: 'utf8', stdio: 'pipe' })
    git('init', '-q')
    git('-c', 'user.email=a@b', '-c', 'user.name=a', 'commit', '-q', '--allow-empty', '-m', 'one')
    git('tag', 'contract-v0.1.0')
    assert.equal(run(root, '--out', join(root, 'fresh')).status, 1)
    git('add', 'packages')
    git('-c', 'user.email=a@b', '-c', 'user.name=a', 'commit', '-q', '-m', 'two')
    const moved = run(root, '--out', join(root, 'fresh'))
    assert.equal(moved.status, 1)
    assert.match(
      moved.err,
      /contract-v0\.1\.0 already exists at another commit: refusing to overwrite/,
    )
    git('tag', '-f', 'contract-v0.1.0')
    assert.equal(run(root, '--out', join(root, 'fresh'), '--tag', 'contract-v0.1.0').status, 0)
    const wrongTag = run(root, '--out', join(root, 'fresh'), '--tag', 'contract-v9.9.9')
    assert.match(
      wrongTag.err,
      /the tag is contract-v9\.9\.9 but the packages are contract-v0\.1\.0/,
    )
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})

// @obligation AC-46
void test('AC-46: verifyPin refuses a tarball whose sha256 differs from pins.json and accepts the pinned one', () => {
  const root = fixture()
  try {
    const out = join(root, 'out')
    assert.equal(run(root, '--out', out).status, 0)
    const tgz = join(out, 'baori-tokens-0.1.0.tgz')
    const good = run(root, '--out', out, '--verify', tgz)
    assert.equal(good.status, 0)
    assert.match(good.out, /baori-tokens-0\.1\.0\.tgz matches pins\.json/)
    const bytes = readFileSync(tgz)
    bytes[bytes.length - 1] = (bytes.at(-1) ?? 0) ^ 1
    writeFileSync(tgz, bytes)
    const bad = run(root, '--verify', tgz, '--pins', join(out, 'pins.json'))
    assert.equal(bad.status, 1)
    assert.match(bad.err, /differs from pins\.json .*: refusing it/)
    const unknown = join(out, 'other.tgz')
    writeFileSync(unknown, 'x')
    assert.match(run(root, '--out', out, '--verify', unknown).err, /pins\.json has no pin/)
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})

void test('contract:pack names a files entry that is not built yet', () => {
  const root = fixture()
  try {
    rmSync(join(root, 'packages/view/static'), { recursive: true })
    const result = run(root, '--out', join(root, 'out'))
    assert.equal(result.status, 1)
    assert.match(result.err, /static is missing: build the package first/)
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})
