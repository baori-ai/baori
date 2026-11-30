import { readHud, type Hud } from './hud.js'
import { readEstimate, readLastStage } from './ledger.js'
import { liveSessions } from './liveness.js'
import { NONE, UNKNOWN, type PaqadLive, type PaqadRead } from './types.js'

export type { PaqadLive, PaqadRead } from './types.js'

/** The newest hud of a live session on this branch; unknown when a live session's hud could not be read. */
async function liveHud(
  root: string,
  branch: string | null,
  now: Date,
): Promise<Hud | 'unknown' | null> {
  let damaged = false
  const huds: Hud[] = []
  for (const session of await liveSessions(root, now)) {
    const hud = await readHud(root, session)
    if (hud.status === 'unknown') damaged = true
    else if (hud.status === 'ok' && branch !== null && hud.value.branch === branch)
      huds.push(hud.value)
  }
  const newest = huds.sort((a, b) => b.generatedAt - a.generatedAt)[0]
  return newest ?? (damaged ? 'unknown' : null)
}

/**
 * What Paqad says about the change running on this branch, read only from the root .paqad/. The live session
 * is the one whose heartbeat is fresh and whose hud names this branch (FR-4). A damaged ledger file marks only its
 * own part unknown, so the hud's paused and elapsed parts still show. Never writes, never throws.
 */
export async function readPaqadSurface(
  root: string,
  branch: string | null,
  now: Date,
): Promise<PaqadRead<PaqadLive>> {
  const hud = await liveHud(root, branch, now)
  if (hud === null) return NONE
  if (hud === 'unknown') return UNKNOWN
  const dir = hud.changeDir
  const [estimate, lastStage] =
    dir === null
      ? [NONE, NONE]
      : await Promise.all([
          hud.estimate === null ? readEstimate(root, dir, hud.changeId) : NONE,
          readLastStage(root, dir),
        ])
  return {
    status: 'ok',
    value: {
      changeId: hud.changeId,
      startedAt: hud.startedAt,
      estimate: hud.estimate ?? (estimate.status === 'ok' ? estimate.value : null),
      paused: hud.paused,
      lastStage: lastStage.status === 'ok' ? lastStage.value : null,
      estimateUnknown: estimate.status === 'unknown',
      stageUnknown: lastStage.status === 'unknown',
    },
  }
}
