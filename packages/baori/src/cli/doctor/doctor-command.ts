import { commandEnvironment, type Environment } from '../../config.js'
import type { Io } from '../io.js'
import { doctorReport } from './doctor-report.js'
import { doctorLines } from './doctor-table.js'

/** What baori doctor was asked for. */
export interface DoctorFlags {
  readonly json: boolean
  readonly fakes: boolean
}

/**
 * baori doctor: a green or grey dot per connection, or one JSON object with --json. It exits 1 when
 * a connection an agent grants is grey, and only reports with --fakes.
 */
export function doctorCommand(
  { json, fakes }: DoctorFlags,
  io: Io,
  environment: Environment = commandEnvironment(),
): Promise<number> {
  const report = doctorReport({ root: io.cwd, mode: fakes ? 'fakes' : 'live', environment })
  if (json) io.out(JSON.stringify(report))
  else
    doctorLines(report).forEach((line) => {
      io.out(line)
    })
  return Promise.resolve(report.ready ? 0 : 1)
}

/** The same table at baori dev startup, on fakes: information only, never a stop. */
export function printDoctor(io: Io, root: string, environment = commandEnvironment()): void {
  for (const line of doctorLines(doctorReport({ root, mode: 'fakes', environment }))) io.out(line)
}
