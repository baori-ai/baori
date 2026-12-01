import { walkPlan, type Plan } from '@baori/contract'

import { embeddingMeaningUndeclared } from '../errors/config/models.js'
import type { StorageDriver } from './storage-drivers.js'

/** Why search by meaning is off when a knowledge driver does not declare it; doctor and build both say it. */
export const meaningOffReason = 'the driver does not declare it'

/** Whether any installed storage driver for knowledge declares search by meaning. */
const declaresMeaning = (drivers: readonly StorageDriver[]): boolean =>
  drivers.some((one) => one.kind === 'knowledge' && one.abilities.meaning)

/** Refuses a knowledge set pinned to an embedding model while no installed storage driver declares meaning. */
export function checkMeaning(
  plans: readonly { readonly plan: Plan }[],
  drivers: readonly StorageDriver[],
): void {
  if (declaresMeaning(drivers)) return
  for (const one of plans)
    walkPlan(one.plan, (step) => {
      if (step.kind === 'knowledge' && step.embedding !== undefined)
        throw embeddingMeaningUndeclared(step.set, step.embedding)
    })
}
