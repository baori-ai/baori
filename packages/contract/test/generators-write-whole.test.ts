import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { mkdirSync, mkdtempSync, readFileSync, rmSync, statSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'
import { pathToFileURL } from 'node:url'

const at = (path: string): string => new URL(`../${path}`, import.meta.url).pathname

void test('the generators replace each output whole, so a suite reading it beside them never sees it half written', () => {
  const runs = [
    ['generate-readers.ts', 'reader/state.json'],
    ['generate-types.ts', 'src/types.ts'],
  ] as const
  for (const [script, output] of runs) {
    const before = { inode: statSync(at(output)).ino, text: readFileSync(at(output), 'utf8') }
    execFileSync(process.execPath, ['--import', 'tsx', at(`scripts/${script}`)], {
      stdio: 'ignore',
    })
    assert.notEqual(statSync(at(output)).ino, before.inode, `${script} wrote ${output} in place`)
    assert.equal(readFileSync(at(output), 'utf8'), before.text)
  }
})

void test('a pack beside a generator leaves out the half-written <file>.<pid>.next it renames from', async () => {
  const dir = mkdtempSync(join(tmpdir(), 'baori-pack-next-'))
  try {
    writeFileSync(join(dir, 'package.json'), JSON.stringify({ name: 'p', files: ['reader'] }))
    mkdirSync(join(dir, 'reader'))
    writeFileSync(join(dir, 'reader/state.json'), '{}')
    writeFileSync(join(dir, 'reader/state.json.4242.next'), '{')
    const packer = (await import(
      pathToFileURL(at('../../scripts/contract-pack/tarball.mjs')).href
    )) as { tarball: (root: string) => Buffer }
    writeFileSync(join(dir, 'p.tgz'), packer.tarball(dir))
    const listed = execFileSync('tar', ['-tzf', join(dir, 'p.tgz')], { encoding: 'utf8' })
    assert.deepEqual(listed.trim().split('\n'), [
      'package/package.json',
      'package/reader/state.json',
    ])
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
})
