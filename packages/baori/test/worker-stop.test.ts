import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { existsSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { startWorker } from '../src/worker/index.js'
import { copyOf, gone } from './cli-support.js'
import { context, post, shopPlan } from './worker-support.js'

const loadsFile = 'baori-loads'

const hangsFromThirdLoad = [
  "import { appendFileSync, readFileSync } from 'node:fs'",
  "import { tmpdir } from 'node:os'",
  "import { join } from 'node:path'",
  `const loads = join(tmpdir(), '${loadsFile}')`,
  "appendFileSync(loads, 'x')",
  "if (readFileSync(loads, 'utf8').length >= 3) {",
  '  await new Promise(() => setInterval(() => undefined, 1_000))',
  '}',
  '',
].join('\n')

const sealedChildren = (): number[] =>
  spawnSync('ps', ['-A', '-o', 'pid=,ppid=,command='], { encoding: 'utf8' })
    .stdout.split('\n')
    .map((line) => /^\s*(\d+)\s+(\d+)\s+(.*)$/.exec(line))
    .filter(
      (found) => found?.[2] === String(process.pid) && found[3]?.includes('child-entry') === true,
    )
    .map((found) => Number(found?.[1]))

const within = <T>(work: Promise<T>, ms: number, what: string): Promise<T> =>
  Promise.race([
    work,
    new Promise<never>((_, reject) => {
      setTimeout(() => {
        reject(new Error(`${what} took over ${String(ms)} ms`))
      }, ms).unref()
    }),
  ])

void test('a worker stopping while its warm spare is still loading kills the spare and leaves no child', async () => {
  const copy = copyOf('worker-shop')
  try {
    const agent = join(copy.root, 'app/agents/shop/Shop.ts')
    writeFileSync(agent, hangsFromThirdLoad + readFileSync(agent, 'utf8'))
    const worker = await startWorker({ root: copy.root, plan: await shopPlan(), port: 0 })
    const report = await post(worker, '/execute', { path: 'reports', input: {}, context })
    const scratch = (report.json.output as { tmpdir: string }).tmpdir
    await post(worker, '/execute', { path: 'reports', input: {}, context })
    const loads = join(scratch, loadsFile)
    const counted = (): number => (existsSync(loads) ? readFileSync(loads, 'utf8').length : 0)
    const deadline = performance.now() + 60_000
    while (counted() < 3) {
      assert.ok(performance.now() < deadline, `the children loaded ${String(counted())} times`)
      await new Promise((resolve) => setImmediate(resolve))
    }
    const children = sealedChildren()
    assert.ok(children.length >= 2, String(children))
    await within(worker.stop(), 20_000, 'the stop')
    assert.ok(children.every(gone), String(children.filter((pid) => !gone(pid))))
  } finally {
    copy.drop()
  }
})
