import { existsSync } from 'node:fs'
import { join } from 'node:path'

import { context, post, startShop } from '../worker-support.js'

const worker = await startShop()
const report = await post(worker, '/execute', { path: 'reports', input: {}, context })
const output = report.json.output as { pid: number; tmpdir: string }
process.stdout.write(`${String(output.pid)}\n`)
void post(worker, '/execute', { path: 'spins', input: {}, context }).catch(() => undefined)
const deadline = performance.now() + 10_000
while (!existsSync(join(output.tmpdir, 'spinning')) && performance.now() < deadline) {
  await new Promise((resolve) => setImmediate(resolve))
}
process.exit(0)
