import assert from 'node:assert/strict'
import { execFileSync, spawnSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

const script = fileURLToPath(new URL('../scripts/contract-pack.mjs', import.meta.url))

const write = (root: string, path: string, text: string): void => {
  mkdirSync(join(root, path, '..'), { recursive: true })
  writeFileSync(join(root, path), text)
}

const git = (root: string, ...args: string[]): string =>
  execFileSync('git', ['-C', root, '-c', 'user.email=a@b', '-c', 'user.name=a', ...args], {
    encoding: 'utf8',
    stdio: 'pipe',
  })

/** A pre-launch checkout: every package at 1.0.0, committed, with origin/main at HEAD. */
const fixture = (version = '1.0.0'): string => {
  const root = mkdtempSync(join(tmpdir(), 'baori-rc-'))
  const manifest = (name: string, files: string[], v = version): string =>
    JSON.stringify({ name, version: v, files })
  write(root, 'packages/contract/package.json', manifest('@baori/contract', ['dist']))
  write(root, 'packages/contract/dist/index.js', 'export const a = 1\n')
  write(
    root,
    'packages/contract/src/pinning/schema-versions.ts',
    'export const PRE_LAUNCH = true as boolean\n',
  )
  write(root, 'packages/signer/package.json', manifest('@baori/signer', ['dist']))
  write(root, 'packages/signer/dist/index.js', 'export const s = 1\n')
  write(root, 'packages/view/package.json', manifest('@baori/view', ['static'], '0.1.0'))
  write(root, 'packages/view/static/index.html', '<!doctype html>\n')
  write(root, 'packages/tokens/package.json', manifest('@baori/tokens', ['src'], '0.1.0'))
  write(root, 'packages/tokens/src/tokens.css', ':root { --space-1: 0.25rem; }\n')
  git(root, 'init', '-q')
  git(root, 'add', '.')
  git(root, 'commit', '-q', '-m', 'one')
  git(root, 'update-ref', 'refs/remotes/origin/main', 'HEAD')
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

const withFixture = (body: (root: string) => void, version?: string): void => {
  const root = fixture(version)
  try {
    body(root)
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
}

// @obligation UE-02
// @obligation AC-11
// @obligation AC-2
void test('UE-02 AC-2: contract-v1.0.0-rc.1 on main packs the contract and signer tarballs with their sha256', () => {
  withFixture((root) => {
    const out = join(root, 'out')
    const result = run(root, '--out', out, '--tag', 'contract-v1.0.0-rc.1')
    assert.equal(result.status, 0, result.err)
    const pins = JSON.parse(readFileSync(join(out, 'pins.json'), 'utf8')) as {
      version: string
      tag: string
      packages: Record<string, { file: string; sha256: string }>
    }
    assert.equal(pins.tag, 'contract-v1.0.0-rc.1')
    assert.equal(pins.version, '1.0.0')
    for (const name of ['@baori/contract', '@baori/signer']) {
      const pin = pins.packages[name]
      assert.ok(pin !== undefined, name)
      const bytes = readFileSync(join(out, pin.file))
      const sum = createHash('sha256').update(bytes).digest('hex')
      assert.equal(sum, pin.sha256, name)
      assert.equal(readFileSync(join(out, `${pin.file}.sha256`), 'utf8'), `${sum}  ${pin.file}\n`)
    }
    assert.equal(pins.packages['@baori/signer']?.file, 'baori-signer-1.0.0.tgz')
    const rc12 = run(root, '--out', join(root, 'twelve'), '--tag', 'contract-v1.0.0-rc.12')
    assert.equal(rc12.status, 0, rc12.err)
    assert.equal(run(root, '--out', join(root, 'check'), '--tag', 'contract-v1.0.0-rc.1').status, 0)
    assert.equal(run(root, '--out', out, '--check').status, 0)
  })
})

// @obligation UE-02
// @obligation AC-2
void test('UE-02 AC-2: rc.0, rc.01, a missing N, a bare contract-v1.0.0 and no tag are refused', () => {
  withFixture((root) => {
    const out = join(root, 'out')
    for (const tag of [
      'contract-v1.0.0-rc.0',
      'contract-v1.0.0-rc.01',
      'contract-v1.0.0-rc.',
      'contract-v1.0.0-rc',
      'contract-v1.0.0',
      'contract-v1.1.0-rc.1',
      'contract-v1.0.0-rc.1x',
    ]) {
      const result = run(root, '--out', out, '--tag', tag)
      assert.equal(result.status, 1, tag)
      assert.match(
        result.err,
        /is not a release candidate: before launch the tag is contract-v1\.0\.0-rc\.<N>/,
        tag,
      )
    }
    const none = run(root, '--out', out)
    assert.equal(none.status, 1)
    assert.match(
      none.err,
      /before launch name the release candidate: --tag contract-v1\.0\.0-rc\.<N>/,
    )
  })
})

// @obligation UE-02
// @obligation AC-2
void test('UE-02 AC-2: a package version other than 1.0.0 is refused before launch', () => {
  withFixture((root) => {
    const result = run(root, '--out', join(root, 'out'), '--tag', 'contract-v1.0.0-rc.1')
    assert.equal(result.status, 1)
    assert.match(
      result.err,
      /the packages are 1\.1\.0, but before launch every contract stays at 1\.0\.0/,
    )
  }, '1.1.0')
})

// @obligation UE-02
// @obligation AC-2
void test('UE-02 AC-2: a commit that is not an ancestor of origin/main is refused', () => {
  withFixture((root) => {
    git(root, 'commit', '-q', '--allow-empty', '-m', 'off main')
    const result = run(root, '--out', join(root, 'out'), '--tag', 'contract-v1.0.0-rc.1')
    assert.equal(result.status, 1)
    assert.match(result.err, /must be cut from main: HEAD is not an ancestor of origin\/main/)
    git(root, 'update-ref', 'refs/remotes/origin/main', 'HEAD')
    assert.equal(run(root, '--out', join(root, 'out'), '--tag', 'contract-v1.0.0-rc.1').status, 0)
  })
})

// @obligation UE-02
// @obligation AC-2
void test('UE-02 AC-2: an existing rc tag is never moved, and a missing signer package is named', () => {
  withFixture((root) => {
    git(root, 'tag', 'contract-v1.0.0-rc.1')
    git(root, 'commit', '-q', '--allow-empty', '-m', 'two')
    git(root, 'update-ref', 'refs/remotes/origin/main', 'HEAD')
    const moved = run(root, '--out', join(root, 'out'), '--tag', 'contract-v1.0.0-rc.1')
    assert.equal(moved.status, 1)
    assert.match(
      moved.err,
      /contract-v1\.0\.0-rc\.1 already exists at another commit: refusing to overwrite/,
    )
    assert.equal(run(root, '--out', join(root, 'out'), '--tag', 'contract-v1.0.0-rc.2').status, 0)
    rmSync(join(root, 'packages/signer'), { recursive: true })
    const noSigner = run(root, '--out', join(root, 'next'), '--tag', 'contract-v1.0.0-rc.3')
    assert.equal(noSigner.status, 1)
    assert.match(noSigner.err, /packages\/signer is missing: every tag ships its tarball/)
  })
})
