#!/usr/bin/env node
// npm create baori: runs baori create with the same arguments, through the same code.
import process from 'node:process'

import { cliEntry, createBaori } from '../dist/index.js'

const line = (stream) => (text) => stream.write(`${text}\n`)
const io = { cwd: process.cwd(), out: line(process.stdout), err: line(process.stderr) }
const { main } = await import(cliEntry())
process.exitCode = await createBaori(process.argv.slice(2), io, main)
