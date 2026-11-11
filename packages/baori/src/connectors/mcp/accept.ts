import { notMcp } from '../../errors/connectors/mcp.js'
import { comparePin, mcpConnections, showChanges, type PinRun } from './check-pins.js'
import { writePin } from './pin-file.js'
import { notePin } from './pin-state.js'

/** A pin check that can reach the servers. */
export type Reaching = PinRun & { readonly list: NonNullable<PinRun['list']> }

/** Stops with the mcp connections listed when the name is not one of them. */
export function mcpConnection(run: Pick<PinRun, 'connections'>, connection: string): string {
  const known = mcpConnections(run.connections)
  if (!known.includes(connection)) throw notMcp(connection, known)
  return connection
}

/**
 * Accepts what the server of one connection lists now: shows the diff it is about to accept, then
 * writes the pin whole. Only the named connection is asked and written. With nothing changed it
 * says so and writes nothing.
 */
export async function acceptPin(run: Reaching, name: string): Promise<void> {
  const connection = mcpConnection(run, name)
  const { pinned, fetched, changes } = await comparePin(run, connection)
  if (pinned !== undefined && changes.length === 0) {
    notePin(run.root, connection, 'matching')
    run.say(`${connection}: nothing to accept. The pinned tool list matches the server.`)
    return
  }
  showChanges(run, connection, changes)
  const file = writePin(run.root, fetched)
  notePin(run.root, connection, 'matching')
  const what =
    pinned === undefined
      ? `pinned ${String(fetched.tools.length)} tools`
      : `accepted ${String(changes.length)} changed ${changes.length === 1 ? 'tool' : 'tools'}`
  run.say(`${connection}: ${what}. Commit ${file}.`)
}
