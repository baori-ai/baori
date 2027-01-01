// @obligation AC-129, AC-131
import assert from 'node:assert/strict'
import { existsSync, readFileSync, rmSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { judged, keptAfter, levelOf, type Kept, type Score } from '../src/case-test/evals/score.js'
import { main } from '../src/cli/main.js'
import { checkGate, gateReceiptOf } from '../src/release/gate-receipt.js'
import { keep } from './cli-support.js'
import {
  AGENT,
  answered,
  caseText,
  command,
  ended,
  gate,
  manifestWith,
  ofAgent,
  put,
  withAgent,
} from './evals/support.js'

const live = ['test', '--evals', '--live', '--yes']
const scores = (root: string): { agents: Record<string, Kept> } =>
  JSON.parse(readFileSync(join(root, 'evals/scores.json'), 'utf8')) as {
    agents: Record<string, Kept>
  }

const scored = (passed: number, amount: number | null, digest = 'sha256:now'): Score => ({
  digest,
  measured_at: '2026-12-30T10:00:00Z',
  cases: Array.from({ length: 10 }, (_, at) => ({
    case: `case-${String(at)}`,
    passes: at < passed ? 3 : 2,
    tries: 3,
  })),
  cost: amount === null ? null : { amount, currency: 'EUR' },
})
const level = { number: 0.8, from: 'agent.yaml' } as const
const against = (now: Score, before: Score) =>
  judged('refund', { measured: now, baseline: before }, level)

void test('AC-129: two passes of three are no pass, a score under its number blocks with both numbers, and one at its number passes', () =>
  withAgent(async (root) => {
    for (const name of ['a', 'b']) put(root, `evals/${AGENT}/${name}.yaml`, caseText(name))
    let turn = 0
    const flaky = await command(root, live, ({ input }) => {
      turn += 1
      return ended(input.text === 'a' || turn % 3 !== 0, 0.01)
    })
    assert.equal(flaky.code, 1)
    const kept = scores(root).agents[AGENT]?.measured
    assert.deepEqual(kept?.cases, [
      { case: 'a', passes: 3, tries: 3 },
      { case: 'b', passes: 2, tries: 3 },
    ])
    manifestWith(root, (text) => `${text}\nevals: { reliability: 0.51 }\n`)
    const under = await gate(root)
    assert.deepEqual(
      [ofAgent(under)?.state, ofAgent(under)?.score, ofAgent(under)?.level],
      ['blocked', 0.5, 0.51],
    )
    assert.throws(
      () => {
        checkGate(under)
      },
      { code: 'release-evals-blocked', message: /It scores 0\.5 and its level is 0\.51/u },
    )
    manifestWith(root, (text) => text.replace('0.51', '0.5'))
    const at = await gate(root)
    checkGate(at)
    assert.equal(ofAgent(at)?.state, 'passed')
    const alone = { ...at, evals: at.evals?.filter(({ agent }) => agent === AGENT) ?? [] }
    const receipt = gateReceiptOf(root, alone, { cases: {} })
    assert.deepEqual(receipt.checks.at(-1), {
      name: 'evals',
      verdict: 'pass',
      strength: 'deterministic',
    })
  }))

void test('AC-129: a cost rise of 20 percent passes, one of 21 blocks, and an unknown cost or a better score does not block', () => {
  const before = scored(9, 0.05, 'sha256:before')
  assert.equal(against(scored(9, 0.06), before).state, 'passed')
  const dear = against(scored(9, 0.0605), before)
  assert.equal(dear.state, 'blocked')
  assert.match(dear.lines[0] ?? '', /costs 0\.0605 EUR, more than 20 percent above the 0\.05 EUR/u)
  assert.equal(against(scored(10, 0.0605), before).state, 'passed')
  assert.equal(against(scored(9, 0.0605), scored(9, null)).state, 'passed')
  assert.equal(against(scored(9, null), before).state, 'passed')
  const dollars = { ...scored(9, 1), cost: { amount: 1, currency: 'USD' } }
  assert.equal(against(dollars, before).state, 'passed')
  assert.equal(
    against(scored(7, 0.0605), before).lines.filter((one) => one.includes('blocked')).length,
    2,
  )
})

void test('AC-129: a score the gate refused for its cost never becomes the one to compare with', () => {
  const first = scored(9, 0.05, 'sha256:first')
  const dear = keptAfter('refund', scored(9, 0.09, 'sha256:dear'), { measured: first })
  assert.equal(dear.baseline, first)
  const again = keptAfter('refund', scored(9, 0.1, 'sha256:dearer'), dear)
  assert.equal(again.baseline, first)
  const same = keptAfter('refund', { ...first }, { measured: first })
  assert.equal(same.baseline, undefined)
})

void test('AC-129: a score with an unknown cost in between does not hide a rise', () => {
  const first = scored(9, 0.05, 'sha256:first')
  const unknown = { ...scored(9, 0, 'sha256:unknown'), cost: null }
  const between = keptAfter('refund', unknown, { measured: first })
  assert.equal(judged('refund', between, level).state, 'passed')
  const dear = keptAfter('refund', scored(9, 0.5, 'sha256:dear'), between)
  assert.deepEqual(dear.baseline, first)
  assert.equal(judged('refund', dear, level).state, 'blocked')
  const never = keptAfter('refund', scored(9, 0.5, 'sha256:dear'), { measured: unknown })
  assert.deepEqual(never.baseline, unknown)
})

void test('AC-129: the level is the declared number, else the one of the risk', () => {
  const of = (risk: 'low' | 'medium' | 'high') => levelOf({ risk }).number
  assert.deepEqual([of('low'), of('medium'), of('high')], [0.8, 0.9, 0.95])
  assert.deepEqual(levelOf({ risk: 'high', evals: { reliability: 0.7 } }), {
    number: 0.7,
    from: 'agent.yaml',
  })
})

void test('AC-129: a real model run needs a yes, says the most it can spend first, and is refused with no budget', () =>
  withAgent(async (root) => {
    put(root, `evals/${AGENT}/a.yaml`, caseText('a'))
    let runs = 0
    const count = () => {
      runs += 1
      return ended(true, 0.01)
    }
    const asked = ['test', '--evals', '--live', '--agent', AGENT]
    for (const answer of [undefined, false]) {
      const no = await answered({ root, args: asked, answer }, count)
      assert.equal(no.code, 1)
      assert.match(no.lines.join('\n'), /3 runs on real models, at most 0\.15 EUR in all/u)
      assert.match(no.errors.join('\n'), /^Nobody agreed to spend/u)
    }
    assert.equal(runs, 0)
    assert.equal(existsSync(join(root, 'evals/scores.json')), false)
    assert.equal((await answered({ root, args: asked, answer: true }, count)).code, 0)
    assert.equal(runs, 3)
    manifestWith(root, (text) => text.replace(/^budget:\n.*\n/mu, ''))
    const uncapped = await command(root, [...asked, '--yes'], count)
    assert.match(uncapped.errors.join('\n'), /has no budget\.run\.money/u)
    assert.equal(runs, 3)
  }))

void test('AC-131: a failing case names agent, case, tries, level and next command, and an agent with no cases reads not measured', () =>
  withAgent(async (root) => {
    const none = await gate(root)
    assert.deepEqual(ofAgent(none)?.lines, [
      `${AGENT}: not measured, it has no eval cases. Next: npx baori make:eval ${AGENT}`,
    ])
    checkGate(none)
    assert.equal(gateReceiptOf(root, none, { cases: {} }).checks.at(-1)?.verdict, 'inconclusive')
    const io = keep(root)
    assert.equal(await main(['make:eval', AGENT], io), 0, io.errors.join('\n'))
    assert.deepEqual(io.lines, [
      `Wrote evals/${AGENT}/first-case.yaml`,
      'Name the folder in agent.yaml:',
      `  evals: { cases: evals/${AGENT} }`,
      `Next: fill in the case, then npx baori test --evals --agent ${AGENT}`,
    ])
    const unmeasured = await gate(root)
    assert.match(ofAgent(unmeasured)?.lines[0] ?? '', /not measured, no run on its real models/u)
    let turn = 0
    await command(root, live, () => ended((turn += 1) !== 2, 0.01))
    const lines = ofAgent(await gate(root))?.lines
    assert.deepEqual(lines, [
      `${AGENT}: blocked. It scores 0 and its level is 0.95, the level of its risk. The score is the share of cases that pass all 3 runs.`,
      '  first-case: passed 2 of 3 tries.',
      `  Next: change the agent, then npx baori test --evals --agent ${AGENT} --live.`,
    ])
    put(root, `evals/${AGENT}/first-case.yaml`, caseText('new'))
    const stale = await gate(root)
    assert.match(
      ofAgent(stale)?.lines[0] ?? '',
      /its last score is from another plan, model or set/u,
    )
    checkGate(stale)
  }))

void test('AC-131: a case, a folder, a score file or a flag that cannot be used is refused with its reason', () =>
  withAgent(async (root) => {
    const refused = async (args: readonly string[], why: RegExp): Promise<void> => {
      const ran = await command(root, args, () => ended(true))
      assert.equal(ran.code, 1, args.join(' '))
      assert.match(ran.errors.join('\n'), why)
    }
    const empty = await command(root, ['test', '--evals'], () => ended(true))
    assert.deepEqual([empty.code, empty.lines.length], [0, 2])
    await refused(['test', '--evals', '--agent', 'nobody'], /has no agent nobody/u)
    await refused(['test', '--evals', '--fast'], /takes --agent, --live and --yes only/u)
    await refused(['test', '--evals', '--yes'], /--yes agrees to spend/u)
    await refused(['make:eval'], /takes the name of one agent/u)
    await refused(['make:eval', 'nobody'], /has no agent nobody/u)
    const file = `evals/${AGENT}/a.yaml`
    for (const [text, why] of [
      ['a: &x 1\n', /a\.yaml cannot be used: The case file holds an anchor/u],
      [`agent: ${AGENT}\n`, /a\.yaml cannot be used: /u],
      [caseText('a').replace(AGENT, 'other'), /is a case of other, not of note-desk/u],
    ] as const) {
      put(root, file, text)
      await refused(['test', '--evals'], why)
    }
    put(root, file, caseText('a'))
    for (const text of ['{', '[]', '{"agents":{"note-desk":{"measured":{}}}}']) {
      put(root, 'evals/scores.json', text)
      await assert.rejects(gate(root), { code: 'eval-scores-broken' })
    }
    rmSync(join(root, 'evals/scores.json'))
    for (const folder of ['../cases', '/tmp', '.']) {
      manifestWith(
        root,
        (text) => `${text.replace(/\nevals:.*\n/u, '')}\nevals: { cases: ${folder} }\n`,
      )
      await refused(['test', '--evals'], /is no folder inside this project/u)
    }
    manifestWith(root, (text) => text.replace(/cases: .* \}/u, `cases: ./evals/${AGENT}/ }`))
    const said = await command(root, ['test', '--evals'], () => ended(false))
    assert.equal(said.code, 1)
    assert.match(said.lines.join('\n'), /FAIL a\n/u)
  }))
