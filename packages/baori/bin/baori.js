#!/usr/bin/env node
import { existsSync } from 'node:fs'
import process from 'node:process'
import { URL } from 'node:url'

const built = (file) => new URL(`../dist/cli/${file}`, import.meta.url)

if (!existsSync(built('main.js'))) {
  process.stderr.write(
    'Baori is not built yet. Run npm run build at the repository root, then try again.\n',
  )
  process.exit(1)
}

const { floorRefusal } = await import(built('floor.js').href)
const refusal = floorRefusal(process.versions.node)
if (refusal !== undefined) {
  process.stderr.write(`${refusal}\n`)
  process.exit(1)
}

const { main } = await import(built('main.js').href)
const line = (stream) => (text) => stream.write(`${text}\n`)
const io = { cwd: process.cwd(), out: line(process.stdout), err: line(process.stderr) }
process.exit(await main(process.argv.slice(2), io))
