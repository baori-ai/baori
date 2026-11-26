import assert from 'node:assert/strict'
import { cpSync, existsSync, mkdtempSync, readdirSync, readFileSync, rmSync } from 'node:fs'
import { join, relative } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { releaseCommand } from '../src/cli/release/release-command.js'
import { nextMinor, shipCommand, shipPointer } from '../src/cli/ship/ship-command.js'
import { shipFlagsOf } from '../src/cli/ship/ship-flags.js'
import { baoriVersion } from '../src/cli/make/connector-workflow.js'
import { keep } from './cli-support.js'
import { testKey } from './release/release-support.js'
import { commandSeams, shopProject } from './release/release-projects.js'

const here = fileURLToPath(new URL('.', import.meta.url))
const files = ['release.json', 'release.sigstore.json', 'source.tar.zst']

const copyBeside = (root: string): string => {
  const copy = mkdtempSync(join(here, '__fixtures__', 'tmp-'))
  cpSync(root, copy, {
    recursive: true,
    filter: (from) => !/\/\.baori\/(?:ship|last-release\.json)/u.test(from),
  })
  return copy
}

// @obligation AC-23
// @obligation AC-80
void test('AC-23 AC-80: baori ship prints one pointer line, then writes the same bundle bytes as release on a copy', async () => {
  const scratch = shopProject(testKey('rsa'))
  const shipped = keep(scratch.root)
  await shipCommand(shipFlagsOf([]), shipped, commandSeams(scratch))
  const copy = copyBeside(scratch.root)
  try {
    const released = keep(copy)
    await releaseCommand(
      { target: 'source', sign: 'test' },
      released,
      commandSeams({ ...scratch, root: copy }),
    )
    assert.equal(shipped.lines[0], shipPointer())
    assert.ok(shipPointer().includes('baori release'))
    assert.ok(shipPointer().includes(`removed in ${nextMinor(baoriVersion)}`))
    const after = shipped.lines.slice(1).map((line) => line.replaceAll(scratch.root, '<root>'))
    assert.deepEqual(
      after,
      released.lines.map((line) => line.replaceAll(copy, '<root>')),
    )
    for (const file of files) {
      const a = readFileSync(join(scratch.root, '.baori/ship/1', file))
      assert.deepEqual(a, readFileSync(join(copy, '.baori/ship/1', file)), file)
    }
  } finally {
    rmSync(copy, { recursive: true, force: true })
    scratch.drop()
  }
})

const sources = (dir: string): string[] =>
  readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const path = join(dir, entry.name)
    if (entry.isDirectory()) return entry.name.startsWith('tmp-') ? [] : sources(path)
    return /\.(ts|mjs)$/u.test(entry.name) ? [path] : []
  })

// @obligation AC-23
void test('AC-23: no hand-over file or import remains in the package', () => {
  const name = ['hand', 'over'].join('-')
  assert.equal(existsSync(join(here, '../src/cli/ship', `${name}.ts`)), false)
  const importing = [join(here, '../src'), here]
    .flatMap(sources)
    .filter((file) => readFileSync(file, 'utf8').includes(`/${name}.js'`))
  assert.deepEqual(
    importing.map((file) => relative(here, file)),
    [],
  )
})

// @obligation AC-80
void test('AC-80: ship is removed in the next minor version', () => {
  assert.equal(nextMinor('0.1.0'), '0.2.0')
  assert.equal(nextMinor('1.9.3'), '1.10.0')
})
