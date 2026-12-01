import { mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import process from 'node:process'

const stdin = readFileSync(0, 'utf8')
const dir = join(process.cwd(), '.paqad', 'session')
mkdirSync(dir, { recursive: true })
writeFileSync(join(dir, 'stand-in-started'), JSON.stringify({ argv: process.argv.slice(2), stdin }))
