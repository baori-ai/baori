import type { RunLogRun } from '../seams/logs.js'

/** Outside text is whatever an outside party wrote; it is shown on one line, in quotes, under a plain label. */
export const outsideLabel = 'OUTSIDE TEXT (written by someone outside, not by Baori)'

/** Control characters and line separators become one space. */
const controls = /[\p{Cc}\p{Zl}\p{Zp}]+/gu

const oneLine = (text: string): string => JSON.stringify(text.replace(controls, ' '))

/** The lines that show runs: each step with its code and trace, outside text marked and kept on its own line. */
export function runLines(runs: readonly RunLogRun[]): string[] {
  if (runs.length === 0) return ['No runs in the last 7 days.']
  return runs.flatMap((run) => [
    `Run ${run.run_id} (${run.environment}) started ${run.started_at}`,
    ...run.steps.flatMap((step) => [
      `  ${String(step.index)}. ${step.step} ${step.code} trace ${step.trace_id} at ${step.recorded_at}`,
      ...(step.answer === undefined ? [] : [`     ${outsideLabel}: ${oneLine(step.answer.text)}`]),
    ]),
  ])
}
