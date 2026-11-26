import assert from 'node:assert/strict'
import { mkdirSync, symlinkSync, writeFileSync, chmodSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'
import { zstdCompressSync } from 'node:zlib'

import { isKeptOut, sourceArchiveOf } from '../src/release/source/source-archive.js'
import { gitAt, type Git } from '../src/release/source/git.js'
import { tarOf } from '../src/release/source/tar.js'
import { archivePaths, git } from './release/release-support.js'
import { scratchProject } from './release/release-projects.js'

const tracked = (files: readonly string[]): Git => ({
  commit: () => 'a'.repeat(40),
  dirty: () => false,
  files: () => files,
  authors: () => [],
  remote: () => undefined,
})

// @obligation AC-20
void test('AC-20: two runs over the same tracked files give the same archive digest', () => {
  const scratch = scratchProject()
  try {
    mkdirSync(join(scratch.root, 'app'), { recursive: true })
    writeFileSync(join(scratch.root, 'app/run.sh'), 'echo made-up\n')
    chmodSync(join(scratch.root, 'app/run.sh'), 0o755)
    symlinkSync('run.sh', join(scratch.root, 'app/link.sh'))
    git(scratch.root, 'add', '-A')
    git(scratch.root, 'commit', '-q', '-m', 'more files')
    const first = sourceArchiveOf(scratch.root, gitAt(scratch.root))
    const second = sourceArchiveOf(scratch.root, gitAt(scratch.root))
    assert.equal(first.digest, second.digest)
    assert.deepEqual(Buffer.from(first.bytes), Buffer.from(second.bytes))
    const paths = archivePaths(first.bytes)
    assert.deepEqual(paths, [...paths].sort())
    assert.ok(paths.includes('app/link.sh') && paths.includes('package-lock.json'))
  } finally {
    scratch.drop()
  }
})

// @obligation AC-20
void test('AC-20: the real case, .env files and .baori outside pinned never enter the archive', () => {
  for (const path of ['.baori/cases/C-1.yaml', '.env', 'app/.env.local', '.baori/people.json'])
    assert.equal(isKeptOut(path), true, path)
  for (const path of ['.baori/pinned/project.json', 'app/env.ts', 'package-lock.json'])
    assert.equal(isKeptOut(path), false, path)
})

// @obligation AC-20
void test('AC-20: a source with no tracked lockfile is refused with the fix', () => {
  const scratch = scratchProject()
  try {
    assert.throws(
      () => sourceArchiveOf(scratch.root, tracked(['package.json', 'gone.ts'])),
      (error: Error & { code?: string }) =>
        error.code === 'release-no-lockfile' && error.message.includes('commit package-lock.json'),
    )
  } finally {
    scratch.drop()
  }
})

// @obligation AC-20
void test('AC-20: a long path is split into the ustar prefix and one that fits nowhere is refused', () => {
  const deep = `${'d'.repeat(90)}/${'n'.repeat(90)}.ts`
  assert.deepEqual(
    archivePathsOfTar(tarOf([{ path: deep, mode: 0o644, bytes: new Uint8Array(3) }])),
    [deep],
  )
  assert.throws(
    () => tarOf([{ path: 'x'.repeat(120), mode: 0o644 }]),
    /release-input-broken|cannot be read/,
  )
  assert.throws(() => tarOf([{ path: 'l', mode: 0o777, link: 'y'.repeat(120) }]), /longer than/)
})

function archivePathsOfTar(tar: Buffer): string[] {
  return archivePaths(new Uint8Array(zstdCompressSync(tar)))
}
