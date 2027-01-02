/** baori create run again from inside a project an earlier create made (AC-10). */
import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { mkdirSync, rmSync, symlinkSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { createCommand, createFlagsOf } from '../src/cli/create/create-command.js'
import { createProject } from '../src/create/create.js'
import { CreateRefusal } from '../src/create/errors.js'
import { keep } from './cli-support.js'
import { draft, draftFile, scratch, seams, tree } from './create/create-support.js'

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

/** A project in its own repository, and what each way to start a new one gives from a folder inside it. */
async function projectWith(run: (root: string) => Promise<void>): Promise<void> {
  const dir = scratch()
  try {
    execFileSync('git', ['init', '-q', dir.root])
    await createProject(dir.root, draft as never, seams())
    await run(dir.root)
  } finally {
    dir.drop()
  }
}

const refusedInside = (folder: string, project: string) => (error: unknown) => {
  assert.ok(error instanceof CreateRefusal)
  assert.equal(
    error.message,
    `${folder} is inside the Baori project at ${project}, so nothing was written. Work on that project in ${project}/agents, or run baori create in a folder outside it.`,
  )
  return true
}

const ways: readonly (readonly [string, readonly string[]])[] = [
  ['--draft', ['--draft', 'draft.json']],
  ['--example', ['--example', 'support-triage']],
  ['neither', []],
  ['npm create baori with no flag', ['--starter']],
]
for (const [way, flags] of ways)
  void test(`AC-79: create with ${way} is refused in agents/app and deeper, before any word of an example, and writes nothing`, () =>
    projectWith(async (root) => {
      const once = tree(root)
      const deep = ['agents/app', 'agents/app/refund-helper/steps', 'agents/new/one']
      for (const folder of deep) {
        const io = keep(root)
        const args = createFlagsOf([folder, ...flags])
        await assert.rejects(
          createCommand(args, io, seams()),
          refusedInside(join(root, folder), root),
        )
        assert.deepEqual([io.lines, io.errors], [[], []])
      }
      const inside = keep(join(root, 'agents/app'))
      await assert.rejects(createCommand(createFlagsOf(flags), inside, seams()), CreateRefusal)
      assert.deepEqual([inside.lines, tree(root)], [[], once])
    }))

void test('AC-79: a link into agents/ is refused too, and a second app in its own parent folder beside the first is not', () =>
  projectWith(async (root) => {
    symlinkSync(join(root, 'agents', 'app'), join(root, 'short'))
    await assert.rejects(
      createCommand(createFlagsOf([join(root, 'short', 'x')]), keep(root), seams()),
      { code: 'create_inside_project' },
    )
    mkdirSync(join(root, 'services'))
    const file = draftFile(join(root, 'services', 'in'))
    const io = keep(root)
    const args = createFlagsOf([join(root, 'services', 'billing'), '--draft', file])
    assert.equal(await createCommand(args, io, seams()), 0, io.errors.join('\n'))
  }))
