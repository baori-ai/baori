/** The beats of a story where a small success happens: a step that did its work and the run went on. */

export interface SiteBeat {
  readonly kind: string
  readonly focus: string
}

const SUCCESSES: ReadonlySet<string> = new Set(['step', 'gate', 'write', 'notify', 'inner'])

/** The beat a run that did not complete stopped at: the last one before its finish. */
const stopOf = (beats: readonly SiteBeat[], completed: boolean): number =>
  completed ? -1 : beats.findIndex(({ kind }) => kind === 'finish') - 1

/** Whether each beat is a small success: its step did its work, no fallback followed it and the run did not stop there. */
export const cheerSites = (beats: readonly SiteBeat[], completed: boolean): readonly boolean[] => {
  const stop = stopOf(beats, completed)
  return beats.map((beat, at) => {
    const next = beats[at + 1]
    const failed = next?.kind === 'fallback' && next.focus === beat.focus
    return SUCCESSES.has(beat.kind) && !failed && at !== stop
  })
}
