import process from 'node:process'
import { URL } from 'node:url'

const built = (file) => new URL(`../packages/baori/dist/${file}`, import.meta.url).href

await import(built('compile/evaluate/resolve-hook.js'))
const { devCommand } = await import(built('cli/dev-command.js'))
const { buildGuard } = await import(built('cli/guard-process.js'))
const line = (stream) => (text) => stream.write(`${text}\n`)
const io = { cwd: process.cwd(), out: line(process.stdout), err: line(process.stderr) }
const seams = { buildGuard: (build) => buildGuard({ ...build, tags: ['testclock'] }) }
process.exit(await devCommand({ port: 0 }, io, seams))
