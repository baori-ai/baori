#!/usr/bin/env node
// Baori MCP, local only. Starts the server on this process's stdio; protocol on stdout, logs on stderr.
import process from 'node:process'
import { fileURLToPath } from 'node:url'

import { start } from '../dist/server.js'

const code = await start({
  file: fileURLToPath(import.meta.url),
  projectRoot: process.cwd(),
  stdin: process.stdin,
  stdout: (text) => process.stdout.write(text),
  stderr: (text) => process.stderr.write(text),
})
process.exitCode = code
