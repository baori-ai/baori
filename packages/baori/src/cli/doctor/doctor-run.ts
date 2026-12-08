import { readCryptoReport } from '../crypto/crypto-command.js'
import { doctorCommand } from './doctor-command.js'
import { cryptoWarnings, type CryptoCheck } from './doctor-crypto.js'
import { guardSignIns } from './doctor-signins.js'
import { guardStore } from './doctor-store.js'
import { builtGuardTools } from './doctor-tools.js'
import { guardWebhooks } from './doctor-webhooks.js'
import type { Io } from '../io.js'
import { doctorFlagsOf } from '../parse-flags.js'

/** What doctor's crypto warnings may be given in a test; the real probe, guard and clock otherwise. */
export interface DoctorCryptoSeams {
  readonly probe?: () => boolean
  readonly read?: (url: string) => Promise<CryptoCheck['report'] & object>
  readonly now?: () => Date
}

/** baori doctor with the readers that look at the real guard store, tools, sign-ins and webhooks. */
export async function doctorRun(
  rest: readonly string[],
  io: Io,
  seams: DoctorCryptoSeams = {},
): Promise<number> {
  const flags = doctorFlagsOf(rest)
  const code = await doctorCommand(
    {
      ...flags,
      readStore: guardStore,
      readTools: builtGuardTools,
      readSignIns: guardSignIns,
      readWebhooks: guardWebhooks,
    },
    io,
  )
  const report =
    flags.console === undefined
      ? undefined
      : await (seams.read ?? readCryptoReport)(flags.console).catch(() => undefined)
  const warnings = cryptoWarnings({
    ...(seams.probe && { probe: seams.probe }),
    ...(report && { report }),
    now: seams.now?.() ?? new Date(),
  })
  // JSON output stays one object, so its warnings go to the error stream.
  const say = flags.json ? io.err : io.out
  for (const warning of warnings) say(`Warning: ${warning}`)
  return code
}
