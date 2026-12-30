/** baori create run again from inside a project an earlier create made (AC-10). */
import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { rmSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { createCommand, createFlagsOf } from '../src/cli/create/create-command.js'
import { createProject } from '../src/create/create.js'
import { CreateRefusal } from '../src/create/errors.js'
import { keep } from './cli-support.js'
import { draft, scratch, seams, tree } from './create/create-support.js'

// @obligation AC-10
void test('AC-10: create inside a created project finds the bundle file at the git top and writes no second one', async () => {
  const dir = scratch()
  try {
    execFileSync('git', ['init', '-q', dir.root])
    await createProject(dir.root, draft as never, seams())
    const once = tree(dir.root)
    const inside = join(dir.root, 'agents')
    await assert.rejects(createProject(inside, draft as never, seams()), (error: unknown) => {
      assert.ok(error instanceof CreateRefusal)
      assert.equal(error.code, 'create_project_exists')
      return true
    })
    const io = keep(inside)
    assert.equal(await createCommand(createFlagsOf([]), io, seams()), 0)
    assert.match(io.lines[0] ?? '', /already has \.paqad\/configs\/bundle\.yaml; nothing changed/u)
    assert.deepEqual(tree(dir.root), once)
  } finally {
    dir.drop()
  }
})

// @obligation AC-10
void test('AC-10: a missing bundle file goes back to the git top, where create put it, from inside agents/ too', async () => {
  const dir = scratch()
  try {
    execFileSync('git', ['init', '-q', dir.root])
    await createProject(dir.root, draft as never, seams())
    const once = tree(dir.root)
    rmSync(join(dir.root, '.paqad/configs/bundle.yaml'))
    const io = keep(join(dir.root, 'agents'))
    assert.equal(await createCommand(createFlagsOf([]), io, seams()), 0)
    assert.match(io.lines[0] ?? '', /^Added \.\.\/\.paqad\/configs\/bundle\.yaml to/u)
    assert.deepEqual(tree(dir.root), once)
  } finally {
    dir.drop()
  }
})
