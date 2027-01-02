import { readCryptoReport } from '../crypto/crypto-command.js'
import { doctorCommand } from './doctor-command.js'
import { cryptoWarnings, type CryptoCheck } from './doctor-crypto.js'
import { guardSignIns } from './doctor-signins.js'
import { guardStore } from './doctor-store.js'
import { presenceLines, type PresenceCheck } from './doctor-presence.js'
import { builtGuardTools } from './doctor-tools.js'
import { guardWebhooks } from './doctor-webhooks.js'
import { buildGuard } from '../guard-process.js'
import type { Io } from '../io.js'
import { doctorFlagsOf, doctorHelp } from '../parse-flags.js'

/** What doctor's crypto warnings and presence lines may be given in a test; the real ones otherwise. */
export interface DoctorCryptoSeams {
  readonly probe?: () => boolean
  readonly read?: (url: string) => Promise<CryptoCheck['report'] & object>
  readonly now?: () => Date
  readonly presence?: PresenceCheck
}

async function warningsOf(address: string | undefined, seams: DoctorCryptoSeams) {
  const report =
    address === undefined
      ? undefined
      : await (seams.read ?? readCryptoReport)(address).catch(() => undefined)
  return cryptoWarnings({
    ...(seams.probe && { probe: seams.probe }),
    ...(report && { report }),
    now: seams.now?.() ?? new Date(),
  })
}

/** baori doctor with the readers that look at the real guard store, tools, sign-ins and webhooks. */
export async function doctorRun(
  rest: readonly string[],
  io: Io,
  seams: DoctorCryptoSeams = {},
): Promise<number> {
  if (rest.includes('--help')) {
    for (const line of doctorHelp) io.out(line)
    return 0
  }
  const flags = doctorFlagsOf(rest)
  const code = await doctorCommand(
    {
      ...flags,
      readStore: guardStore,
      readTools: builtGuardTools,
      readSignIns: (root) => guardSignIns(root, buildGuard, flags),
      readWebhooks: guardWebhooks,
    },
    io,
  )
  const say = flags.json ? io.err : io.out
  for (const warning of await warningsOf(flags.console, seams)) say(`Warning: ${warning}`)
  for (const line of presenceLines(seams.presence)) say(line)
  return code
}
