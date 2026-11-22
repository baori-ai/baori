import { refOf, stepEvent, stringOf, type Value } from '../reduce-approval.js'
import { firstLine, type RunState } from '../run-state.js'

const stated = (value: Value): string => firstLine(stringOf(value, 'reason') ?? '')

export const gateStopped = stepEvent((value) => (step) => {
  const action = (value.action ?? {}) as Value
  return {
    ...step,
    sentence: firstLine(stringOf(action, 'reason') ?? stringOf(action, 'to') ?? ''),
  }
})

export const fallbackUsed = stepEvent((value) => (step) => {
  const fallback = refOf(value, 'fallback')
  const error = stringOf(value, 'error')
  return fallback === undefined
    ? step
    : {
        ...step,
        fallback: {
          path: fallback.path,
          ...(error === undefined ? {} : { error: firstLine(error) }),
        },
      }
})

export const blocked = stepEvent((value) => (step) => ({ ...step, sentence: stated(value) }))

export const written = stepEvent((value) => (step) => {
  const operationId = stringOf(value, 'operationId')
  const outcome = stringOf(value, 'outcome')
  return {
    ...step,
    write: {
      ...(operationId === undefined ? {} : { operationId }),
      ...(outcome === undefined ? {} : { outcome }),
    },
  }
})

export const notified = stepEvent((value) => (step) => {
  const channel = stringOf(value, 'channel')
  const to = stringOf(value, 'to')
  const preview = stringOf(value, 'preview')
  return {
    ...step,
    notify: {
      ...(channel === undefined ? {} : { channel }),
      ...(to === undefined ? {} : { to }),
      ...(preview === undefined ? {} : { preview }),
    },
  }
})

export const waited = (ended: boolean): ((run: RunState, value: Value) => RunState) =>
  stepEvent((value) => (step) => {
    const span = stringOf(value, 'for')
    return { ...step, wait: { ...(span === undefined ? {} : { for: span }), ended } }
  })

export const agentFinished = stepEvent((value) => (step) => {
  const outcome = stringOf(value, 'outcome')
  return outcome === undefined ? step : { ...step, agentOutcome: outcome }
})
