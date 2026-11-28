import assert from 'node:assert/strict'
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { stageContext } from '../packages/baori/src/cli/build/image/image-context.js'

const aws = ['AK', 'IA', 'ABCDEFGHIJKLMNOP'].join('')

function project(entries: string): string {
  const root = mkdtempSync(join(tmpdir(), 'baori-scan-acc-'))
  mkdirSync(join(root, '.baori/plans'), { recursive: true })
  writeFileSync(join(root, '.baori/entries.json'), entries)
  writeFileSync(join(root, '.baori/plans/p.json'), '{"id":"01M8HT3D7RWRDKE506V8H6E9JV"}')
  return root
}

// @obligation AC-31
// @obligation SV-50
// @obligation AC-32
// @obligation SV-51
void test('AC-31 and AC-32: a secret in a file the image carries refuses the build, naming file and line, not the value', () => {
  const root = project(`{}\n{"note":"${aws}"}\n`)
  try {
    assert.throws(
      () => stageContext(root),
      (error: Error) =>
        error.message.includes('.baori/entries.json, line 2') &&
        error.message.includes('AWS access key id') &&
        !error.message.includes(aws),
    )
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})

// @obligation AC-33
// @obligation SV-52
void test('AC-33: a clean compiled project stages unchanged', () => {
  const root = project('{"digest":"sha256:' + 'ab12'.repeat(16) + '"}')
  try {
    const context = stageContext(root)
    context.drop()
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})
