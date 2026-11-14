import { commandEnvironment, type Environment } from '../../config.js'
import type { Io } from '../io.js'
import { doctorReport } from './doctor-report.js'
import { doctorLines } from './doctor-table.js'
import type { StoreReader } from './doctor-store.js'
import type { ToolsAnswer } from './doctor-tools.js'

/** What baori doctor was asked for. */
export interface DoctorFlags {
  readonly json: boolean
  readonly fakes: boolean
  /** Reads the store line from the guard; with none doctor shows no store line. */
  readonly readStore?: StoreReader
  /** Asks the guard which tools a live run calls; with none doctor shows no tools rows. */
  readonly readTools?: (root: string) => Promise<ToolsAnswer>
}

/**
 * baori doctor: a green or grey dot per connection, or one JSON object with --json. It exits 1 when
 * a connection an agent grants is grey, and only reports with --fakes.
 */
export async function doctorCommand(
  { json, fakes, readStore, readTools }: DoctorFlags,
  io: Io,
  environment: Environment = commandEnvironment(),
): Promise<number> {
  const store = readStore === undefined ? undefined : await readStore(io.cwd)
  const mode = fakes ? 'fakes' : 'live'
  const tools = readTools === undefined || fakes ? undefined : await readTools(io.cwd)
  const report = doctorReport({
    root: io.cwd,
    mode,
    environment,
    ...(store && { store }),
    ...(tools && { tools }),
  })
  if (json) io.out(JSON.stringify(report))
  else
    doctorLines(report).forEach((line) => {
      io.out(line)
    })
  return report.ready ? 0 : 1
}

/** The same table at baori dev startup, on fakes: information only, never a stop. */
export function printDoctor(io: Io, root: string, environment = commandEnvironment()): void {
  for (const line of doctorLines(doctorReport({ root, mode: 'fakes', environment }))) io.out(line)
}
