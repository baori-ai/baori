import type { StreamSource } from './sse.js'

type Fetcher = (url: string, init: RequestInit) => Promise<Response>

const dataOf = (frame: string): string | undefined => {
  const lines = frame
    .split('\n')
    .filter((line) => line.startsWith('data:'))
    .map((line) => line.slice(5).trimStart())
  return lines.length === 0 ? undefined : lines.join('\n')
}

async function pump(body: ReadableStream<Uint8Array>, source: StreamSource): Promise<void> {
  const reader = body.getReader()
  const decoder = new TextDecoder()
  let held = ''
  for (;;) {
    const { done, value } = await reader.read()
    if (done) return
    held += decoder.decode(value, { stream: true })
    const frames = held.split('\n\n')
    held = frames.pop() ?? ''
    for (const frame of frames) {
      const data = dataOf(frame)
      if (data !== undefined) source.onmessage?.({ data })
    }
  }
}

/**
 * A stream read with fetch, which can send the key as a bearer where EventSource cannot. It keeps
 * the EventSource shape the stream code drives: open, each message, and an error when it ends.
 */
export function fetchSource(url: string, key: string, fetcher: Fetcher = fetch): StreamSource {
  const stop = new AbortController()
  const source: StreamSource = {
    onmessage: null,
    onerror: null,
    onopen: null,
    close: () => {
      stop.abort()
    },
  }
  const headers = { authorization: `Bearer ${key}`, accept: 'text/event-stream' }
  void fetcher(url, { headers, signal: stop.signal })
    .then(async (response) => {
      if (!response.ok || response.body === null) throw new Error('refused')
      source.onopen?.()
      await pump(response.body, source)
      throw new Error('ended')
    })
    .catch(() => {
      if (!stop.signal.aborted) source.onerror?.()
    })
  return source
}
