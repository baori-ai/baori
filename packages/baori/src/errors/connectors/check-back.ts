import { BuildError } from '../BuildError.js'
import { place, type Where } from '../where.js'

/** A check-back on a tool that is not slow, so no ticket waits for it. */
export function checkBackNotSlow(where: Where): BuildError {
  return new BuildError(
    'check-back-not-slow',
    `${where.cls} ${place(where)} declares checkBack, but only a slow tool waits for an outside job. ` +
      'Remove checkBack, or declare readonly slow = true on the tool.',
  )
}

/** A check-back interval that is no duration or is under one minute. */
export function checkBackTooShort(where: Where, value: string): BuildError {
  return new BuildError(
    'check-back-too-short',
    `${where.cls} ${place(where)} declares checkBack = '${value}', but a check-back is a duration of at ` +
      "least one minute, such as '5m'. Make it 1m or longer.",
  )
}
