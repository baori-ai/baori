import { parseArgs } from 'node:util'

import { recordCall, type Named } from '../../connectors/record/record.js'
import { badFlag } from '../../errors/cli.js'
import type { Io } from '../io.js'
import type { CliSeams } from '../main.js'
import { terminalConfirm } from './confirm.js'
import { openConnections } from './open.js'

/** The usage of baori connections:record, for its refusals and its help. */
export const usage = `baori connections:record <connection> <tool> --input '<json>'`

/** The connection, the tool and the input baori connections:record takes. No input is {}. */
export function recordedOf(args: readonly string[]): Named {
  const options = { input: { type: 'string' } } as const
  const parsed = parseArgs({ args: [...args], options, allowPositionals: true, strict: false })
  const unknown = Object.keys(parsed.values).find((name) => name !== 'input')
  if (unknown !== undefined) {
    throw badFlag(`baori connections:record has no flag --${unknown}`, usage)
  }
  const [connection, tool, ...more] = parsed.positionals
  if (connection === undefined || tool === undefined || more.length > 0) {
    throw badFlag('baori connections:record takes one connection and one of its tools', usage)
  }
  const { input = '{}' } = parsed.values
  if (typeof input !== 'string') throw badFlag('--input needs a value', usage)
  return { connection, tool, input }
}

/**
 * baori connections:record: runs one named call of an MCP tool once and stores its answer, so the
 * tool answers on fakes with no server. It ends with 0 when an answer was stored or the person
 * said no, and a sentence and 1 for everything else.
 */
export async function recordCommand(named: Named, io: Io, seams: CliSeams): Promise<number> {
  const { run, reach } = await openConnections(io, seams.buildGuard)
  const confirm = (seams.terminal ?? terminalConfirm)()
  try {
    const recorder = { ...run, call: reach.call, ...(confirm === undefined ? {} : { confirm }) }
    await recordCall(recorder, named)
    return 0
  } finally {
    reach.close()
  }
}
