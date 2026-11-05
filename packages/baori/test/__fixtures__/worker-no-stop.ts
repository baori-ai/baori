import { context, post, startShop } from '../worker-support.js'

const worker = await startShop()
const report = await post(worker, '/execute', { path: 'reports', input: {}, context })
const output = report.json.output as { pid: number }
process.stdout.write(`${String(output.pid)}\n`)
