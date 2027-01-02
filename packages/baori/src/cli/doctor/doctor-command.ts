import { commandEnvironment, type Environment } from '../../config.js'
import type { Io } from '../io.js'
import { doctorReport, type DoctorReport } from './doctor-report.js'
import { doctorLines } from './doctor-table.js'
import type { SignInsReader } from './doctor-signins.js'
import type { StoreReader } from './doctor-store.js'
import type { ToolsAnswer } from './doctor-tools.js'
import { withoutUser } from './doctor-address.js'
import { doctorWebhooks, type WebhooksReader } from './doctor-webhooks.js'
import { webhookPlans } from '../../webhooks/registration.js'

/** What baori doctor was asked for. */
export interface DoctorFlags {
  readonly json: boolean
  readonly fakes: boolean
  /** Reads the store line from the guard; with none doctor shows no store line. */
  readonly readStore?: StoreReader
  /** Asks the guard which tools a live run calls; with none doctor shows no tools rows. */
  readonly readTools?: (root: string) => Promise<ToolsAnswer>
  /** Asks the guard for each person sign-in's state; with none doctor shows no sign-in rows. */
  readonly readSignIns?: SignInsReader
  /** The guard's public address the vendors send webhooks to; with none doctor names the path alone. */
  readonly console?: string
  /** Where the running guard that holds the store answers; the guard binary's own default when absent. */
  readonly url?: string
  /** An operator key of that guard, never printed. */
  readonly key?: string
  /** Asks the guard each webhook's registration state on live; with none doctor shows how each is registered. */
  readonly readWebhooks?: WebhooksReader
  /** The time a rotation's end date is judged against; the clock's when absent. */
  readonly now?: () => Date
}

/** The webhook rows: each rotation in progress and each registration, asked of the vendor on live with --console. */
async function webhooksOf(flags: DoctorFlags, root: string, environment: Environment) {
  const publicAddress = flags.console
  const asked = publicAddress !== undefined && !flags.fakes ? flags.readWebhooks : undefined
  const states = await asked?.(root, {
    plans: webhookPlans(root),
    publicAddress: publicAddress ?? '',
  })
  return doctorWebhooks({
    root,
    environment,
    now: flags.now?.() ?? new Date(),
    ...(publicAddress === undefined ? {} : { publicAddress: withoutUser(publicAddress) }),
    ...(states === undefined ? {} : { states }),
  })
}

/** What doctor asks the guard: the store, and on live the tools a run calls and each sign-in's state. */
async function guardAnswers(flags: DoctorFlags, root: string) {
  const store = await flags.readStore?.(root)
  if (flags.fakes) return { store }
  return { store, tools: await flags.readTools?.(root), signIns: await flags.readSignIns?.(root) }
}

/**
 * baori doctor: a green or grey dot per connection, or one JSON object with --json. It exits 1 when
 * a connection an agent grants is grey, and only reports with --fakes.
 */
export async function doctorCommand(
  flags: DoctorFlags,
  io: Io,
  environment: Environment = commandEnvironment(),
): Promise<number> {
  const { store, tools, signIns } = await guardAnswers(flags, io.cwd)
  const webhooks = await webhooksOf(flags, io.cwd, environment)
  const mode = flags.fakes ? 'fakes' : 'live'
  const report = doctorReport({
    root: io.cwd,
    mode,
    environment,
    ...(store && { store }),
    ...(tools && { tools }),
    ...(signIns && { signIns }),
    ...(webhooks && { webhooks }),
  })
  if (flags.json) io.out(JSON.stringify(report))
  else
    doctorLines(report).forEach((line) => {
      io.out(line)
    })
  return report.ready ? 0 : 1
}

/**
 * The table at baori dev startup, printed from a report doctorReport made: on fakes it is information only, on live
 * it is judged. The heading follows mode, so no fakes heading prints on live.
 */
export function printDoctor(report: DoctorReport, io: Io, mode: 'fakes' | 'live'): void {
  for (const line of doctorLines({ ...report, mode })) io.out(line)
}
