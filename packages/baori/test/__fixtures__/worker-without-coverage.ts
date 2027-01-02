import { fileURLToPath } from 'node:url'

const [what, target] = process.argv.slice(2)
Reflect.deleteProperty(process.env, 'NODE_V8_COVERAGE')
const { compileAgent } = await import('../../src/index.js')
const { startWorker } = await import('../../src/worker/index.js')

const root = fileURLToPath(new URL('./worker-shop/', import.meta.url))
const plan = await compileAgent({ root, agent: 'shop' })
const worker = await startWorker({ root, plan, port: 0 })
const answer = await fetch(`${worker.url}/execute`, {
  method: 'POST',
  headers: { 'content-type': 'application/json' },
  body: JSON.stringify({
    agent: 'shop',
    path: 'triesIt',
    input: { what, target },
    context: {},
  }),
})
process.stdout.write(await answer.text())
await worker.stop()
