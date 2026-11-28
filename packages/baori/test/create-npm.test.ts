// @obligation AC-32
import assert from 'node:assert/strict'
import { join } from 'node:path'
import { test } from 'node:test'

import { createCommand, createFlagsOf } from '../src/cli/create/create-command.js'
import type { Io } from '../src/cli/io.js'
import { keep } from './cli-support.js'
import { draftFile, scratch, seams, tree } from './create/create-support.js'

/** The create-baori package's own source, loaded at run time: it is another workspace project. */
const shim = new URL('../../create-baori/src/index.ts', import.meta.url).href
const { createBaori } = (await import(shim)) as {
  createBaori: (
    argv: readonly string[],
    io: Io,
    main: (args: readonly string[], io: Io) => Promise<number>,
  ) => Promise<number>
}

/** baori's CLI entry for the one command this test runs, through the real create code. */
const createOnly = (args: readonly string[], io: Io): Promise<number> => {
  const [command, ...rest] = args
  assert.equal(command, 'create')
  return createCommand(createFlagsOf(rest), io, seams())
}

void test('AC-32: npm create baori and baori create give identical output trees for the same flags', async () => {
  const dir = scratch()
  try {
    const file = draftFile(join(dir.root, 'in'))
    const flags = ['app one', '--draft', file]
    const byNpm = keep(join(dir.root, 'npm'))
    const byBaori = keep(join(dir.root, 'baori'))
    assert.equal(await createBaori(flags, byNpm, createOnly), 0)
    assert.equal(await createCommand(createFlagsOf(flags), byBaori, seams()), 0)
    const npmTree = tree(join(dir.root, 'npm', 'app one'))
    assert.ok(Object.keys(npmTree).length > 10)
    assert.deepEqual(npmTree, tree(join(dir.root, 'baori', 'app one')))
  } finally {
    dir.drop()
  }
})
