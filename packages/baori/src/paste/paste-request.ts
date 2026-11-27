import type { IncomingMessage, ServerResponse } from 'node:http'

/** The most a paste may send: one key or one short list, never a file. */
const bodyLimit = 16 * 1024

/** The headers every answer of the paste page carries: nothing cached, framed, fetched or referred. */
const headers = {
  'content-type': 'text/html; charset=utf-8',
  'cache-control': 'no-store',
  'content-security-policy': "default-src 'none'; form-action 'self'; frame-ancestors 'none'",
  'x-frame-options': 'DENY',
  'x-content-type-options': 'nosniff',
  'referrer-policy': 'no-referrer',
}

/** Sends one HTML answer and closes the connection. */
export function answer(response: ServerResponse, status: number, html: string): void {
  response.writeHead(status, { ...headers, connection: 'close' })
  response.end(html)
}

/** True when the request names this page's own loopback address, so another site's name cannot reach it. */
export function isLocalRequest(request: IncomingMessage, port: number): boolean {
  const allowed = [`127.0.0.1:${String(port)}`, `localhost:${String(port)}`]
  const { host, origin } = request.headers
  if (host === undefined || !allowed.includes(host)) return false
  return origin === undefined || allowed.some((one) => origin === `http://${one}`)
}

/** The form fields of a posted paste, or undefined when the body is not a small form. */
export async function readForm(request: IncomingMessage): Promise<URLSearchParams | undefined> {
  const type = request.headers['content-type'] ?? ''
  if (!type.startsWith('application/x-www-form-urlencoded')) return undefined
  const chunks: Buffer[] = []
  let size = 0
  for await (const chunk of request as AsyncIterable<Buffer>) {
    size += chunk.length
    if (size > bodyLimit) return undefined
    chunks.push(chunk)
  }
  return new URLSearchParams(Buffer.concat(chunks).toString('utf8'))
}
