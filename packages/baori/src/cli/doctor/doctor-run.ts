import { doctorCommand } from './doctor-command.js'
import { guardSignIns } from './doctor-signins.js'
import { guardStore } from './doctor-store.js'
import { builtGuardTools } from './doctor-tools.js'
import { guardWebhooks } from './doctor-webhooks.js'
import type { Io } from '../io.js'
import { doctorFlagsOf } from '../parse-flags.js'

/** baori doctor with the readers that look at the real guard store, tools, sign-ins and webhooks. */
export function doctorRun(rest: readonly string[], io: Io): Promise<number> {
  return doctorCommand(
    {
      ...doctorFlagsOf(rest),
      readStore: guardStore,
      readTools: builtGuardTools,
      readSignIns: guardSignIns,
      readWebhooks: guardWebhooks,
    },
    io,
  )
}
