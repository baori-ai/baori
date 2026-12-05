import assert from 'node:assert/strict'
import {
  existsSync,
  lstatSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  readlinkSync,
  realpathSync,
  rmSync,
  writeFileSync,
} from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, test } from 'node:test'

import { snapshotProject } from '../src/worker/pool/snapshot.js'

const outer = realpathSync(mkdtempSync(join(tmpdir(), 'baori-snapshot-')))
after(() => {
  rmSync(outer, { recursive: true, force: true })
})

const put = (path: string, text = 'x'): void => {
  mkdirSync(join(path, '..'), { recursive: true })
  writeFileSync(path, text)
}

function layout(): { project: string; snapshot: string } {
  const project = join(outer, 'repo/project')
  put(join(project, 'app/tools/Find.ts'), 'old')
  put(join(project, 'package.json'), '{}')
  put(join(project, '.env'), 'SECRET=1')
  put(join(project, '.baori/tools.json'), '{"tools":{}}')
  put(join(project, '.baori/plans/a.json'), '{}')
  put(join(project, 'storage/baori.db'), 'store')
  put(join(project, 'node_modules/near/package.json'))
  put(join(project, 'node_modules/@scope/inner/package.json'))
  put(join(outer, 'repo/node_modules/near/package.json'), 'far')
  put(join(outer, 'repo/node_modules/far/package.json'))
  put(join(outer, 'repo/node_modules/@scope/other/package.json'))
  put(join(outer, 'repo/node_modules/@file'))
  put(join(outer, 'repo/node_modules/.bin/tool'))
  return { project, snapshot: snapshotProject(project, join(outer, 'snapshot')) }
}

// @obligation AC-28
void test('AC-18, AC-20: the snapshot keeps the code the worker started with after the project changes', () => {
  const { project, snapshot } = layout()
  put(join(project, 'app/tools/Find.ts'), 'new')
  assert.equal(readFileSync(join(snapshot, 'app/tools/Find.ts'), 'utf8'), 'old')
  assert.equal(readFileSync(join(snapshot, '.baori/tools.json'), 'utf8'), '{"tools":{}}')
  assert.ok(existsSync(join(snapshot, 'package.json')))
  assert.ok(!existsSync(join(snapshot, '.env')))
  assert.ok(!existsSync(join(snapshot, '.baori/plans')))
  assert.ok(!existsSync(join(snapshot, 'storage')), 'the embedded store is data, not code')
})

void test('the committed answers stay the project own, so a recording made later is read', () => {
  const snapshot = join(outer, 'snapshot')
  const answers = join(snapshot, '.baori/pinned')
  assert.ok(lstatSync(answers).isSymbolicLink())
  assert.equal(readlinkSync(answers), join(outer, 'repo/project/.baori/pinned'))
})

void test('AC-18: every installed package the project reaches is linked, the nearest first', () => {
  const modules = join(outer, 'snapshot/node_modules')
  const target = (name: string): string => readlinkSync(join(modules, name))
  assert.equal(target('near'), join(outer, 'repo/project/node_modules/near'))
  assert.equal(target('far'), join(outer, 'repo/node_modules/far'))
  assert.equal(target('@scope/inner'), join(outer, 'repo/project/node_modules/@scope/inner'))
  assert.equal(target('@scope/other'), join(outer, 'repo/node_modules/@scope/other'))
  assert.equal(target('@file'), join(outer, 'repo/node_modules/@file'))
  assert.ok(!existsSync(join(modules, '.bin')))
})
