import { createServer, type IncomingMessage, type ServerResponse } from 'node:http'

import type { Event, Plan } from '@baori/contract'

import { answerOf, send, sendFile, type LearnedOptions, type Scripted } from './fake-guard-files.js'

export type { Scripted } from './fake-guard-files.js'

export interface FakeOptions extends LearnedOptions {
  readonly plan: Plan
  readonly samples?: readonly unknown[]
  readonly mode?: string
  readonly allowRemote?: boolean
  readonly runs?: readonly object[]
  readonly approvals?: readonly object[]
  readonly parked?: readonly object[]
  readonly events?: readonly Event[]
  readonly codes?: readonly object[]
  /** The step test results a dev guard serves; absent, the route answers like a guard without the feed. */
  readonly stepTests?: readonly object[]
  readonly search?: (query: URLSearchParams) => object
  readonly onStart?: () => Scripted
  readonly onAnswer?: (body: object) => Scripted
  readonly onSettle?: (body: object) => Scripted
  /** The keys a live guard takes; any other key is refused with 401 and the sentence below. */
  readonly keys?: readonly string[]
  /** The page policy the guard sends with every page and asset, as the real guard does. */
  readonly policy?: string
  /** Reads that fail with 500, as a module the guard cannot answer. */
  readonly failing?: readonly string[]
}

const PANE_PAGE = '/console/pane'

export const KEY_REFUSAL = 'This call needs a valid key. Ask the project owner for one.'

interface Held {
  readonly options: FakeOptions
  readonly lists: {
    runs: readonly object[]
    approvals: readonly object[]
    parked: readonly object[]
    samples: readonly unknown[]
  }
  readonly events: Event[]
  readonly posts: { readonly url: string; readonly body: object }[]
  readonly streams: string[]
  readonly open: Set<ServerResponse>
}

export interface FakeGuard {
  readonly url: string
  readonly posts: Held['posts']
  readonly streams: string[]
  readonly push: (event: Event) => void
  readonly drop: () => void
  readonly set: (change: Partial<Held['lists']>) => void
  readonly script: (events: readonly Event[], change: Partial<Held['lists']>) => void
  readonly close: () => Promise<void>
}

const frame = (event: Event): string =>
  `id: ${String(event.seq ?? 0)}\ndata: ${JSON.stringify(event)}\n\n`

const scriptedPost = ({ options }: Held, pathname: string, body: object): Scripted => {
  const accepted = { status: 200, body: {} }
  if (pathname === '/api/runs')
    return options.onStart?.() ?? { status: 202, body: { runId: 'run_fake' } }
  if (pathname.startsWith('/api/parked')) return options.onSettle?.(body) ?? accepted
  return options.onAnswer?.(body) ?? accepted
}

const receive = async (
  held: Held,
  request: IncomingMessage,
  response: ServerResponse,
): Promise<void> => {
  let text = ''
  for await (const chunk of request) text += String(chunk)
  const body = JSON.parse(text) as object
  const pathname = new URL(request.url ?? '/', 'http://x').pathname
  held.posts.push({ url: pathname, body })
  send(response, scriptedPost(held, pathname, body))
}

const stream = (held: Held, url: URL, response: ServerResponse): void => {
  held.streams.push(url.search)
  response.writeHead(200, { 'content-type': 'text/event-stream' })
  response.flushHeaders()
  const from = Number(url.searchParams.get('from') ?? 0)
  for (const event of held.events) if ((event.seq ?? 0) >= from) response.write(frame(event))
  held.open.add(response)
  response.once('close', () => held.open.delete(response))
}

/** The page, the pane page and the built assets, with the page policy when one is set. */
const servedPage = (held: Held, pathname: string, response: ServerResponse): boolean => {
  const page = pathname === PANE_PAGE ? '/' : pathname
  if (page !== '/' && !page.startsWith('/assets/')) return false
  sendFile(page, response, held.options.policy)
  return true
}

/** A read the test made fail, as a module the guard cannot answer. */
const failed = (held: Held, pathname: string, response: ServerResponse): boolean => {
  if (held.options.failing?.includes(pathname) !== true) return false
  send(response, { status: 500, body: { error: 'This part of the guard is not answering.' } })
  return true
}

const route = (held: Held, request: IncomingMessage, response: ServerResponse): void => {
  const url = new URL(request.url ?? '/', 'http://x')
  const { keys } = held.options
  const asksKey = url.pathname.startsWith('/api/')
  if (asksKey && keys !== undefined && !keys.includes(request.headers.authorization ?? '')) {
    send(response, { status: 401, body: { error: KEY_REFUSAL } })
  } else if (request.method === 'POST') void receive(held, request, response)
  else if (!servedPage(held, url.pathname, response) && !failed(held, url.pathname, response))
    if (url.pathname.endsWith('/events')) stream(held, url, response)
    else send(response, { status: 200, body: answerOf(held.options, held.lists, url) })
}

const controlsOf = (held: Held): Omit<FakeGuard, 'url' | 'close'> => ({
  posts: held.posts,
  streams: held.streams,
  push: (event) => {
    held.events.push(event)
    for (const open of held.open) open.write(frame(event))
  },
  drop: () => {
    for (const open of held.open) open.destroy()
  },
  set: (change) => {
    Object.assign(held.lists, change)
  },
  script: (events, change) => {
    held.events.splice(0, held.events.length, ...events)
    Object.assign(held.lists, change)
  },
})

/** The guard's HTTP boundary, faked, so the real page can be driven through what the walk cannot reach. */
export function startFakeGuard(options: FakeOptions): Promise<FakeGuard> {
  const held: Held = {
    options,
    lists: {
      runs: options.runs ?? [],
      approvals: options.approvals ?? [],
      parked: options.parked ?? [],
      samples: options.samples ?? [{ id: 'sample' }],
    },
    events: [...(options.events ?? [])],
    posts: [],
    streams: [],
    open: new Set(),
  }
  const server = createServer((request, response) => {
    route(held, request, response)
  })
  const close = (): Promise<void> => {
    server.closeAllConnections()
    return new Promise((done) => {
      server.close(() => {
        done()
      })
    })
  }
  return new Promise((resolve) => {
    server.listen(0, '127.0.0.1', () => {
      const { port } = server.address() as { port: number }
      resolve({ ...controlsOf(held), url: `http://127.0.0.1:${String(port)}/`, close })
    })
  })
}
