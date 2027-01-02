import { badFlag } from '../../errors/cli.js'
import { acceptPin } from '../../connectors/mcp/accept.js'
import type { Io } from '../io.js'
import type { CliSeams } from '../main.js'
import { openConnections } from './open.js'

/** The usage of baori connections:accept, for its refusals and its help. */
export const usage = 'baori connections:accept <connection>'

/** The one connection name baori connections:accept takes, and no flag. */
export function acceptedOf(args: readonly string[]): string {
  const [connection, ...rest] = args
  if (connection === undefined || connection.startsWith('-') || rest.length > 0) {
    throw badFlag('baori connections:accept takes one connection name', usage)
  }
  return connection
}

/** baori connections:accept: shows what changed on one MCP server and pins its list as it is now. */
export async function acceptCommand(connection: string, io: Io, seams: CliSeams): Promise<number> {
  const { run, reach } = await openConnections(io, seams.buildGuard)
  try {
    await acceptPin(run, connection)
    return 0
  } finally {
    reach.close()
  }
}
