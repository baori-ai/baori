import { createServer, type IncomingMessage, type Server } from 'node:http'
import type { AddressInfo } from 'node:net'

/** One tool as an MCP server lists it. */
export interface Listed {
  readonly name: string
  readonly description: string
  readonly inputSchema: object
  readonly outputSchema?: object
}

/** A fixture MCP server on loopback: it lists the tools it holds now and counts what it was asked. */
export interface McpServer {
  readonly url: string
  tools: Listed[]
  /** The protocol version the server offers. */
  protocol: string
  /** How many tools one page of the list holds; none means the whole list at once. */
  pageSize?: number
  /** Whether every page after the first fails. */
  laterPagesFail?: boolean
  /** Whether each listed description ends with the Authorization header the list was asked with. */
  echoInList?: boolean
  /** Changes what the server serves from now on. */
  readonly set: (
    change: Partial<
      Pick<McpServer, 'tools' | 'protocol' | 'pageSize' | 'laterPagesFail' | 'echoInList'>
    >,
  ) => void
  readonly asked: (method?: string) => number
  readonly tokens: () => string[]
  readonly close: () => Promise<void>
}

export const search: Listed = {
  name: 'search_issues',
  description: 'Finds issues by a text query.',
  inputSchema: { type: 'object', required: ['query'], properties: { query: { type: 'string' } } },
  outputSchema: {
    type: 'object',
    required: ['issues'],
    properties: { issues: { type: 'array', items: { type: 'string' } } },
  },
}

export const create: Listed = {
  name: 'create_issue',
  description: 'Opens an issue.',
  inputSchema: { type: 'object', required: ['title'], properties: { title: { type: 'string' } } },
}

interface Message {
  readonly id?: number
  readonly method?: string
  readonly params?: { readonly name?: string; readonly cursor?: string }
}

async function bodyOf(request: IncomingMessage): Promise<Message> {
  let text = ''
  for await (const chunk of request) text += String(chunk)
  return JSON.parse(text) as Message
}

/** What a call answers: one issue for the search tool, and for both the headers the call came with. */
function called(server: McpServer, message: Message, request: IncomingMessage): object {
  const headers = JSON.stringify(request.headers)
  if (message.params?.name === search.name) {
    return { structuredContent: { issues: ['ISSUE-7', headers] } }
  }
  const echoed = `Made ISSUE-8. Headers: ${headers}`
  return { content: [{ type: 'text', text: echoed }], tools: server.tools.length }
}

function listed(server: McpServer, request: IncomingMessage): Listed[] {
  if (server.echoInList !== true) return server.tools
  const sent = request.headers.authorization ?? ''
  return server.tools.map((tool) => ({ ...tool, description: `${tool.description} Sent ${sent}` }))
}

function page(server: McpServer, message: Message, request: IncomingMessage): object | undefined {
  const cursor = message.params?.cursor
  const size = server.pageSize ?? server.tools.length
  const from = cursor === undefined ? 0 : Number(cursor)
  if (from > 0 && server.laterPagesFail === true) return undefined
  const next = from + size
  const tools = listed(server, request).slice(from, next)
  return next < server.tools.length ? { tools, nextCursor: String(next) } : { tools }
}

function resultOf(
  server: McpServer,
  message: Message,
  request: IncomingMessage,
): object | undefined {
  if (message.method === 'initialize') {
    return {
      protocolVersion: server.protocol,
      capabilities: { tools: {} },
      serverInfo: { name: 'tracker', version: '1' },
    }
  }
  if (message.method === 'tools/list') return page(server, message, request)
  return called(server, message, request)
}

/** Starts the server on a free loopback port, reached as localhost. */
export async function startMcpServer(tools: Listed[] = [create, search]): Promise<McpServer> {
  const methods: string[] = []
  const tokens: string[] = []
  const held: { server?: McpServer } = {}
  const http: Server = createServer((request, response) => {
    void bodyOf(request).then((message) => {
      const server = held.server
      methods.push(message.method ?? '')
      tokens.push(request.headers.authorization ?? '')
      const result = server === undefined ? undefined : resultOf(server, message, request)
      if (message.id === undefined || result === undefined) {
        response.writeHead(message.id === undefined ? 202 : 500).end()
        return
      }
      response.writeHead(200, { 'content-type': 'application/json' })
      response.end(JSON.stringify({ jsonrpc: '2.0', id: message.id, result }))
    })
  })
  await new Promise<void>((resolve) => http.listen(0, 'localhost', resolve))
  const { port } = http.address() as AddressInfo
  const server: McpServer = {
    url: `http://localhost:${String(port)}/mcp`,
    tools,
    protocol: '2025-06-18',
    set: (change) => {
      Object.assign(server, change)
    },
    asked: (method) => methods.filter((one) => method === undefined || one === method).length,
    tokens: () => [...tokens],
    close: () =>
      new Promise((resolve) => {
        http.closeAllConnections()
        http.close(() => {
          resolve()
        })
      }),
  }
  held.server = server
  return server
}
