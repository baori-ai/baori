import assert from 'node:assert/strict'
import { test } from 'node:test'

import fake from '../fake.js'
import { connector } from '../index.js'

// @obligation AC-28
void test('AC-28: the package declares documentHome naming its own tools, and update takes the version', () => {
  const home = connector.documentHome
  assert.deepEqual(home, {
    store: 'create-file',
    list: 'list-files',
    update: { tool: 'update-file', ifMatch: 'version' },
  })
  assert.equal(connector.tools[home.store].access, 'write')
  assert.equal(connector.tools[home.list].access, 'read')
  assert.equal(connector.tools[home.update.tool].access, 'write')
  assert.ok(home.update.ifMatch in connector.tools[home.update.tool].fields)
})

void test('AC-28: the fake stores a file and each update gives the next version', () => {
  const made = fake['create-file']({ name: 'lesson.md', parent: 'folder', body: 'one' })
  assert.equal(made.version, '1')
  assert.deepEqual(fake['update-file']({ fileId: made.id, body: 'two' }), {
    id: made.id,
    version: '2',
  })
  assert.equal(fake['update-file']({ fileId: made.id }).version, '3')
  assert.equal(fake['update-file']({ fileId: 'nowhere' }).version, '8')
  assert.equal(fake['update-file']().id, 'file-unnamed')
  assert.equal(fake['create-file']().name, 'untitled')
  assert.equal(fake['list-files']({}).files[0].version, '7')
})
