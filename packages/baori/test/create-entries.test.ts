import assert from 'node:assert/strict'
import { join } from 'node:path'
import { test } from 'node:test'

import { createCommand, createFlagsOf } from '../src/cli/create/create-command.js'
import { keep } from './cli-support.js'
import { draftFile, scratch, seams, tree } from './create/create-support.js'

void test('B-01-H step 9: a created project has an http route so baori dev can start its agent', async () => {
  const dir = scratch()
  try {
    const io = keep(dir.root)
    await createCommand(
      createFlagsOf(['p', '--draft', draftFile(join(dir.root, '..', 'in'))]),
      io,
      seams(),
    )
    const files = tree(join(dir.root, 'p'))
    assert.equal(
      files['agents/entries/agents.ts'],
      [
        "import { entry } from 'baori'",
        '',
        "import RefundHelper from '../app/refund-helper/agents/refund-helper/RefundHelper.js'",
        '',
        "entry(['http'], RefundHelper)",
        '',
      ].join('\n'),
    )
  } finally {
    dir.drop()
  }
})
