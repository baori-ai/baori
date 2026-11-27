import assert from 'node:assert/strict'
import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { main } from '../packages/baori/src/cli/main.js'
import { startDevState } from '../packages/baori/src/state/dev-state.js'

const ioAt = (
  cwd: string,
): { cwd: string; out: (l: string) => void; err: (l: string) => void; lines: string[] } => {
  const lines: string[] = []
  return { cwd, lines, out: (l) => lines.push(l), err: (l) => lines.push(l) }
}

// @obligation AC-107
// @obligation AC-40
void test('AC-107 AC-40: baori band reads the state dev writes through the real wiring', async () => {
  const root = join(mkdtempSync(join(tmpdir(), 'baori-band-e2e-')), 'refund-helper')
  try {
    const before = ioAt(root)
    assert.equal(await main(['band'], before), 0)
    assert.match(before.lines.join('\n'), /Baori status not available/u)
    const stop = await startDevState({ root, say: () => undefined })
    stop()
    const after = ioAt(root)
    assert.equal(await main(['band'], after), 0)
    assert.match(after.lines.join('\n'), /^refund-helper: .*\[see\]/mu)
    assert.doesNotMatch(after.lines.join('\n'), /Release/u)
  } finally {
    rmSync(join(root, '..'), { recursive: true, force: true })
  }
})
