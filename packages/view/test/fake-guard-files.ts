import { readFileSync } from 'node:fs'
import type { ServerResponse } from 'node:http'
import { join } from 'node:path'

import { packageRoot } from './bundle-support.js'

export interface Scripted {
  readonly status: number
  readonly body: object
}

const TYPES: Readonly<Record<string, string>> = {
  '.js': 'text/javascript',
  '.css': 'text/css',
  '.html': 'text/html',
  '.woff2': 'font/woff2',
}

export const sendFile = (path: string, response: ServerResponse): void => {
  const file = path === '/' ? 'index.html' : path.slice(1)
  const type = TYPES[file.slice(file.lastIndexOf('.'))] ?? 'text/plain'
  response.writeHead(200, { 'content-type': type })
  response.end(readFileSync(join(packageRoot, 'static', file)))
}

export const send = (response: ServerResponse, { status, body }: Scripted): void => {
  response.writeHead(status, { 'content-type': 'application/json' })
  response.end(JSON.stringify(body))
}
