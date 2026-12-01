import assert from 'node:assert/strict'
import { mkdir } from 'node:fs/promises'
import { join } from 'node:path'
import { test } from 'node:test'

import { listPaqadNames, readPaqadFile } from '../src/band/paqad/files.js'
import { liveSessions } from '../src/band/paqad/liveness.js'
import { NOW, paqadProject, put, session } from './__fixtures__/paqad/tree.js'

void test('a project with no .paqad reads every Paqad file as none', async () => {
  const { root, done } = await paqadProject()
  assert.deepEqual(await readPaqadFile(root, 'session', 'hud', 'ses-sample.json'), {
    status: 'none',
  })
  await done()
})

void test('a path through a Paqad file that is not a folder reads as none', async () => {
  const { root, done } = await paqadProject()
  await put(root, '.paqad/session', 'a file where the session folder belongs')
  assert.deepEqual(await readPaqadFile(root, 'session', 'hud', 'ses-sample.json'), {
    status: 'none',
  })
  await done()
})

void test('a Paqad folder that is not there lists no names', async () => {
  const { root, done } = await paqadProject()
  await mkdir(join(root, '.paqad'))
  assert.deepEqual(await listPaqadNames(root, 'session', 'hud'), [])
  await done()
})

void test('a heartbeat name that is a folder does not make its session live', async () => {
  const { root, done } = await paqadProject()
  await session(root, 'ses-sample')
  await mkdir(join(root, '.paqad/session/hud/ses-folder.live'))
  assert.deepEqual(await liveSessions(root, NOW), ['ses-sample'])
  await done()
})
