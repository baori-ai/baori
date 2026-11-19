import type { StepState } from '../run-state.js'

/** What a waiting AI step waits for, in plain words, by the mode the guard picked for it. */
const WAITING: Readonly<Record<string, string>> = {
  callback: "Waiting for the model's background answer",
  batch: "Waiting for the model's batch answer",
}

/** The plain words a waiting AI step shows for its mode; none for a step that is not waiting or runs live. */
export const modeWords = (state: StepState | undefined): string | undefined =>
  state?.status === 'waiting' && state.modelMode !== undefined
    ? WAITING[state.modelMode.mode]
    : undefined
