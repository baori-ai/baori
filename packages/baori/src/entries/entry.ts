import { record, type AgentClass, type Recorded } from './recorder.js'
import { checkedPath, parseWay } from './ways.js'

/** What registering a way in gives back: .public() marks it open to a call with no key. */
export interface EntryHandle {
  public(): EntryHandle
}

function handle(routes: readonly Recorded[]): EntryHandle {
  const opened: EntryHandle = {
    public() {
      for (const route of routes) route.open = true
      return opened
    },
  }
  return opened
}

function ways(list: readonly string[], agent: AgentClass): EntryHandle {
  return handle(
    list.map((way) => {
      const read = parseWay(way)
      return record({ ...read, agent })
    }),
  )
}

function http(path: string, agent: AgentClass): EntryHandle {
  return handle([record({ kind: 'http', path: checkedPath(path), agent })])
}

function mcp(agent: AgentClass): EntryHandle {
  return handle([record({ kind: 'mcp', agent })])
}

/**
 * Registers ways into an agent from a file in entries/: entry(['http:/refunds', 'mcp'], Refund),
 * entry.http('/refunds', Refund) or entry.mcp(Refund).
 */
export const entry = Object.assign(ways, { http, mcp })
