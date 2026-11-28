import { createServer, type IncomingMessage, type Server, type ServerResponse } from 'node:http'
import type { AddressInfo } from 'node:net'

import { workerPortTaken } from '../errors/worker.js'
import { shapeAnswer, type Shaped } from './answer-shape.js'
import { headerRefusal, isHealth, readObject, routeRefusal, type Refusal } from './http-refusals.js'
import { HeldContexts } from './held/held-contexts.js'
import { answerHeld, contextUnknown, withHeldContext } from './held/held-route.js'
import { dropRoute, holdRoute, reportRoute, type CallRoute, type Fields } from './messages.js'
import type { SealedChild } from './sealed-child.js'
import { recordReport } from '../testing/reports.js'

/** Above the 90 seconds the guard's transport keeps an idle connection. */
const keepAliveMs = 95_000

/** What the socket answers from. */
export interface FrontRequest {
  readonly host: string
  readonly port: number
  readonly child: () => Pick<SealedChild, 'call' | 'alive'>
  readonly isWrite: (agent: string, path: string) => boolean
  /** The contexts held for the guard's item calls; the front makes its own when none is given. */
  readonly held?: HeldContexts
}

/** The front with the contexts it holds. */
type Served = FrontRequest & { readonly held: HeldContexts }

/** A listening front. */
export interface Front {
  readonly port: number
  readonly close: () => Promise<void>
}

function send(
  response: ServerResponse,
  { status, body }: Shaped | { status: number; body?: string },
): void {
  if (response.destroyed || response.writableEnded) return
  if (body === undefined) {
    response.writeHead(status, { 'content-length': 0 }).end()
    return
  }
  response.writeHead(status, { 'content-type': 'application/json' }).end(body)
}

function refuse(response: ServerResponse, { status, sentence }: Refusal): void {
  const body = JSON.stringify({ error: { message: sentence, retryable: false } })
  send(response, { status, body })
}

async function answerCall(
  request: IncomingMessage,
  response: ServerResponse,
  front: Served,
): Promise<void> {
  const route = routeRefusal(request)
  if (typeof route !== 'string') {
    request.resume()
    refuse(response, route)
    return
  }
  const read = await readObject(request)
  if ('status' in read) {
    refuse(response, read)
    return
  }
  if (route === reportRoute) {
    recordReport(read.body)
    send(response, { status: 200, body: '{}' })
    return
  }
  if (route === holdRoute || route === dropRoute) {
    send(response, answerHeld(route, read.body, front.held))
    return
  }
  const body = withHeldContext(read.body, front.held)
  if (body === undefined) {
    send(response, { status: 409, body: contextUnknown })
    return
  }
  await answerChild(response, { route, body }, front)
}

async function answerChild(
  response: ServerResponse,
  { route, body }: { readonly route: CallRoute; readonly body: Fields },
  front: FrontRequest,
): Promise<void> {
  const path = typeof body.path === 'string' ? body.path : ''
  const agent = typeof body.agent === 'string' ? body.agent : ''
  const settled = await front.child().call(route, body)
  send(response, shapeAnswer(settled, { route, path, isWrite: front.isWrite(agent, path) }))
}

async function answer(
  request: IncomingMessage,
  response: ServerResponse,
  front: Served,
): Promise<void> {
  const refusal = headerRefusal(request)
  if (refusal !== undefined) {
    request.resume()
    refuse(response, refusal)
    return
  }
  if (isHealth(request)) {
    send(response, { status: front.child().alive() ? 200 : 503 })
    return
  }
  await answerCall(request, response, front)
}

function listening(server: Server, { host, port }: FrontRequest): Promise<void> {
  return new Promise((resolve, reject) => {
    server.once('error', (error: NodeJS.ErrnoException) => {
      reject(error.code === 'EADDRINUSE' ? workerPortTaken(port) : error)
    })
    server.listen(port, host, resolve)
  })
}

/** Starts the socket. It holds no project code and answers only what is shaped for the guard. */
export async function startFront(front: FrontRequest): Promise<Front> {
  const served: Served = { ...front, held: front.held ?? new HeldContexts() }
  const server = createServer((request, response) => {
    answer(request, response, served).catch(() => {
      send(response, { status: 500 })
    })
  })
  server.keepAliveTimeout = keepAliveMs
  server.on('connection', (socket) => socket.unref())
  await listening(server, front)
  server.unref()
  return {
    port: (server.address() as AddressInfo).port,
    close: () =>
      new Promise((resolve) => {
        server.close(() => {
          resolve()
        })
        server.closeAllConnections()
      }),
  }
}
