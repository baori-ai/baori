import { randomBytes, timingSafeEqual } from 'node:crypto'
import { createServer, type IncomingMessage, type Server, type ServerResponse } from 'node:http'
import type { AddressInfo } from 'node:net'

import type { PasteKeySink } from '../seams/ai-first.js'
import { pasteForm, refusedPage, savedPage } from './paste-html.js'
import { answer, isLocalRequest, readForm } from './paste-request.js'

/**
 * The one-time local paste page (I24, I28; FR-43): a person pastes a connector key into a page on this
 * computer, never into the chat. The key goes to the secret store through the PasteKeySink and only its
 * masked form comes back. The page listens on 127.0.0.1 only, behind a random one-time path, saves once and
 * then closes. The key is never written to a file, a log or any line this module says.
 */
export interface PastePageOptions {
  readonly connector: string
  /** The env key name the pasted value fills, such as ACME_CRM_API_KEY. */
  readonly field: string
  readonly sink: PasteKeySink
  /** The connector's test_key_help, shown as outside text when present. */
  readonly testKeyHelp?: string
  /** How long the page waits for a paste before it closes, 10 minutes unless set. */
  readonly limitMs?: number
  /** Where the page's lines go: the address to open and the masked echo. Never the key. */
  readonly say?: (line: string) => void
}

/** An open paste page: its address, the masked result once saved, and a way to close it early. */
export interface PastePage {
  readonly url: string
  readonly saved: Promise<{ masked: string }>
  close(): Promise<void>
}

interface Saved {
  masked: string
}

const tenMinutes = 10 * 60 * 1000

const sameToken = (given: string | null, token: string): boolean =>
  given !== null &&
  given.length === token.length &&
  timingSafeEqual(Buffer.from(given), Buffer.from(token))

const notFound = refusedPage('This page is not here. Open the address baori printed in the chat.')
const notLocal = refusedPage(
  'This page only answers on this computer. Open the address baori printed.',
)
const badForm = refusedPage(
  'Nothing was saved: the form was not sent whole. Paste the key again and press Save.',
)
const notSaved = refusedPage(
  'The secret store did not take the key, so nothing was saved. Check the server is running, then ask baori for a new paste page.',
)

/** One page's state: its token, whether a save is under way or done, and how it ends. */
interface Flow {
  readonly options: PastePageOptions
  readonly token: string
  readonly port: number
  readonly state: { busy: boolean }
  readonly done: (result: Saved) => void
}

async function save(flow: Flow, request: IncomingMessage, response: ServerResponse): Promise<void> {
  const form = await readForm(request)
  const value = form?.get('value')?.trim() ?? ''
  if (form === undefined || !sameToken(form.get('token'), flow.token) || value === '') {
    answer(response, 400, badForm)
    return
  }
  const { connector, field, sink } = flow.options
  const { state } = flow
  state.busy = true
  try {
    const { masked } = await sink.put(connector, field, value)
    answer(response, 200, savedPage(connector, field, masked))
    flow.done({ masked })
  } catch {
    state.busy = false
    answer(response, 502, notSaved)
  }
}

function handle(
  flow: Flow,
  exchange: { request: IncomingMessage; response: ServerResponse },
): void {
  const { request, response } = exchange
  if (!isLocalRequest(request, flow.port)) {
    answer(response, 403, notLocal)
  } else if (flow.state.busy || request.url !== `/paste/${flow.token}`) {
    answer(response, 404, notFound)
  } else if (request.method === 'GET') {
    answer(response, 200, pasteForm({ ...flow.options, token: flow.token }))
  } else if (request.method === 'POST') {
    void save(flow, request, response)
  } else {
    answer(response, 405, notFound)
  }
}

function shut(server: Server): void {
  server.close()
  server.closeIdleConnections()
}

async function listen(server: Server): Promise<number> {
  await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve))
  return (server.address() as AddressInfo).port
}

/** Opens the paste page on 127.0.0.1 and says its address. It saves one key, then closes. */
export async function openPastePage(options: PastePageOptions): Promise<PastePage> {
  const say = options.say ?? (() => undefined)
  const token = randomBytes(24).toString('base64url')
  const server = createServer()
  const port = await listen(server)
  const state = { busy: false }
  let fail: (error: Error) => void = () => undefined
  const saved = new Promise<Saved>((resolve, reject) => {
    fail = reject
    const flow: Flow = { options, token, port, state, done: resolve }
    server.on('request', (request: IncomingMessage, response: ServerResponse) => {
      handle(flow, { request, response })
    })
  })
  const timer = setTimeout(() => {
    fail(new Error('The paste page closed after waiting too long. Ask baori for a new paste page.'))
  }, options.limitMs ?? tenMinutes)
  const ended = saved.finally(() => {
    clearTimeout(timer)
    state.busy = true
    shut(server)
  })
  void ended.then(
    ({ masked }) => {
      say(`Saved the key for ${options.connector} as ${options.field}: ${masked}.`)
    },
    () => undefined,
  )
  const url = `http://127.0.0.1:${String(port)}/paste/${token}`
  say(`Open ${url} in your browser to paste the key for ${options.connector}. It works once.`)
  const close = async (): Promise<void> => {
    fail(
      new Error(
        'The paste page was closed before a key was saved. Ask baori for a new paste page.',
      ),
    )
    await ended.catch(() => undefined)
  }
  return { url, saved: ended, close }
}
