import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { readFileSync, statSync } from 'node:fs'
import { test } from 'node:test'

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
