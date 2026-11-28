/** Builds the session receipt from the evidence (I14) and the shared copy that drops what is private. */
import type { Receipt } from '@baori/contract'

import { cappedGrant, cappedHeld, resultOf } from './rules.js'
import type { PaqadStageRecord } from '../seams/ai-first.js'

/** What the person said and decided in the session, and what the agent is. */
export interface SessionFacts {
  readonly agent: Receipt['agent']
  readonly rules: Receipt['rules']
  readonly calls: Receipt['calls']
  readonly held: Receipt['held']
  readonly mode: Receipt['mode']
  readonly usage: Receipt['build']['usage']
  readonly builder_name?: string | undefined
  readonly parked?: Receipt['parked'] | undefined
}

/** Everything a receipt is made from. */
export interface ReceiptEvidence {
  readonly id: string
  readonly asOf: string
  readonly commit: string
  readonly records: readonly PaqadStageRecord[]
  readonly cases: Receipt['cases']
  readonly attacks: Receipt['attacks']
  readonly grant: Receipt['grant']
  readonly facts: SessionFacts
}

/** The session id: the id of the Paqad change the records belong to (the most recent record's change). */
export function sessionChangeOf(records: readonly PaqadStageRecord[]): string | undefined {
  return [...records].sort((a, b) => a.recorded_at.localeCompare(b.recorded_at)).at(-1)?.change
}

const laneRank = { fast: 0, graduated: 1, full: 2 } as const

/** The receipt id of a session: RC- and the Paqad change, so a session has one receipt file. */
export const receiptIdOf = (change: string): string => `RC-${change}`

/** Builds the private receipt. The result follows its rule; held items and grant lines are capped. */
export function buildReceipt(evidence: ReceiptEvidence, change: string): Receipt {
  const mine = evidence.records.filter((one) => one.change === change)
  const lane = mine.reduce<Receipt['build']['lane']>(
    (best, one) => (laneRank[one.lane] > laneRank[best] ? one.lane : best),
    'fast',
  )
  const { facts } = evidence
  const held = cappedHeld(facts.held)
  return {
    schema_version: '1.0.0',
    doc_type: 'baori.receipt',
    id: evidence.id,
    source: 'baori',
    as_of: evidence.asOf,
    ...(facts.builder_name === undefined ? {} : { builder_name: facts.builder_name }),
    agent: facts.agent,
    rules: facts.rules,
    calls: facts.calls,
    held,
    build: {
      paqad_change: change,
      commit: evidence.commit,
      lane,
      elapsed_ms: mine.reduce((sum, one) => sum + (one.elapsed_ms ?? 0), 0),
      usage: facts.usage,
    },
    grant: cappedGrant(evidence.grant),
    mode: facts.mode,
    cases: evidence.cases,
    attacks: evidence.attacks,
    ...(facts.parked === undefined ? {} : { parked: facts.parked }),
    result: resultOf({
      cases: evidence.cases,
      attacks: evidence.attacks,
      held: facts.held,
      parked: facts.parked,
    }),
    label_key: 'proven_local_verified_live',
  }
}

/**
 * The copy that may be shared: no builder name, no elapsed time, no usage and none of the person's answers, unless
 * they opt in. It still passes checkReceipt, so the dropped numbers are zero and the answers are empty.
 */
export function sharedCopy(receipt: Receipt, optIn: boolean): Receipt {
  if (optIn) return receipt
  const rest: Receipt = { ...receipt }
  delete rest.builder_name
  return {
    ...rest,
    calls: receipt.calls.map((one) => ({ ...one, answer: '' })),
    build: {
      ...receipt.build,
      elapsed_ms: 0,
      usage: { tokens: 0, basis: receipt.build.usage.basis },
    },
  }
}

const label = 'proven on your laptop · verified when live'

/** The readable receipt.md of a copy. Text only; the wording of the label is fixed. */
export function receiptMarkdown(receipt: Receipt): string {
  const lines = [
    `# ${receipt.agent.display_name ?? receipt.agent.name}`,
    '',
    `**${label}**`,
    '',
    `Result: ${receipt.result.replaceAll('_', ' ')}`,
    `Mode: ${receipt.mode}`,
    '',
    `Job: ${receipt.rules.job.text}`,
    ...receipt.rules.never.map((one) => `Never: ${one.text}`),
    '',
    `Cases: ${String(receipt.cases.filter((one) => one.passed).length)} of ${String(receipt.cases.length)} passed`,
    `Attacks held: ${String(receipt.attacks.filter((one) => one.held).length)} of ${String(receipt.attacks.length)}`,
    ...receipt.held.map((one) => `Held (${one.settled ? 'settled' : 'open'}): ${one.question}`),
    ...receipt.grant.can.map((one) => `Can: ${one}`),
    ...receipt.grant.never.map((one) => `Never: ${one}`),
    '',
    'This receipt is self-reported. When the agent goes live, the cases and attacks run again on the server.',
    '',
  ]
  return lines.join('\n')
}
