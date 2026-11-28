/**
 * The risk in one sentence (I29, FR-67): one plain sentence drawn from the release facts, always naming the release
 * and the day it was true for, and never worded as an approval or a guarantee.
 */
import type { ReleaseFacts } from './facts.js'

/** Words a risk sentence never uses: it reports facts, it does not approve or promise. */
export const NOT_SAID = [
  'approve',
  'approved',
  'approval',
  'guarantee',
  'guaranteed',
  'certified',
  'safe',
  'promise',
  'ensures',
] as const

const money = (cents: number): string => `$${(cents / 100).toFixed(2)}`

function reachOf(reach: readonly string[]): string {
  if (reach.length === 0) return 'it reaches no outside system'
  return `it can reach ${reach.length === 1 ? 'one system' : `${String(reach.length)} systems`} (${reach.join(', ')})`
}

function testsOf(tests: ReleaseFacts['tests']): string {
  if (tests.total === 0) return 'no tests on real cases have run'
  const failed = tests.total - tests.passed
  return `${String(failed)} of ${String(tests.total)} tests on real cases failed`
}

/** Makes the one risk sentence of a release. */
export function riskSentence(facts: ReleaseFacts): string {
  return (
    `As of release ${facts.release} on ${facts.date}, for ${facts.agent}: ${testsOf(facts.tests)}, ` +
    `${reachOf(facts.reach)}, and a run costs about ${money(facts.cost_per_run_cents)}.`
  )
}
