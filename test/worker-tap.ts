import { createServer, type IncomingMessage } from 'node:http'
import type { AddressInfo } from 'node:net'

/** A loopback relay in front of a worker that keeps every message the guard sends it. */
export interface Tap {
  readonly url: string
  readonly heard: () => readonly string[]
  readonly stop: () => void
}

async function bodyOf(request: IncomingMessage): Promise<string> {
  const parts: Buffer[] = []
  for await (const part of request) parts.push(part as Buffer)
  return Buffer.concat(parts).toString('utf8')
}

/** Starts a relay to the worker at target; what the guard sends is kept as text, path first. */
export async function startTap(target: string): Promise<Tap> {
  const heard: string[] = []
  const server = createServer((request, response) => {
    void (async () => {
      const body = await bodyOf(request)
      heard.push(`${String(request.url)} ${body}`)
      const answer = await fetch(target + String(request.url), {
        method: request.method ?? 'POST',
        headers: { 'content-type': request.headers['content-type'] ?? 'application/json' },
        body: request.method === 'GET' ? null : body,
      })
      response.writeHead(answer.status, {
        'content-type': answer.headers.get('content-type') ?? 'application/json',
      })
      response.end(Buffer.from(await answer.arrayBuffer()))
    })()
  })
  await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve))
  return {
    url: `http://127.0.0.1:${String((server.address() as AddressInfo).port)}`,
    heard: () => [...heard],
    stop: () => {
      server.close()
    },
  }
}
