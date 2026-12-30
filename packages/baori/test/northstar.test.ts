import assert from 'node:assert/strict'
import { mkdtemp, readdir, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { afterEach, beforeEach, describe, mock, test } from 'node:test'

import { flagOn, NORTHSTAR_FLAGS, readFacts, type ReleaseFacts } from '../src/northstar/facts.js'
import {
  northstarFlagsOf,
  riskCommand,
  trustCardCommand,
} from '../src/northstar/northstar-command.js'
import { NOT_SAID, riskSentence } from '../src/northstar/risk.js'
import { fingerprint, makeTrustCard, previewNames, untick } from '../src/northstar/trust-card.js'

const facts: ReleaseFacts = {
  release: 'v13',
  date: '2026-11-27',
  agent: 'refund',
  tests: { passed: 18, total: 20 },
  reach: ['mail', 'stripe'],
  cost_per_run_cents: 4,
  builder: 'Ann Lee',
  signers: ['Bo <Kim>', 'Cy Dao'],
}

function capture(cwd: string) {
  const out: string[] = []
  const err: string[] = []
  return { io: { cwd, out: (l: string) => out.push(l), err: (l: string) => err.push(l) }, out, err }
}

const on = (name: string): string | undefined =>
  name === NORTHSTAR_FLAGS.risk || name === NORTHSTAR_FLAGS.card ? 'on' : undefined

// @obligation PI-25 AC-103
void describe('PI-25 AC-103 the risk in one sentence', () => {
  void test('is one sentence naming the release and its date with no approval or guarantee word', () => {
    const sentence = riskSentence(facts)
    assert.match(sentence, /release v13 on 2026-11-27/u)
    assert.equal(sentence.split(/[.!?](?:\s|$)/u).filter((part) => part.trim() !== '').length, 1)
    for (const word of NOT_SAID)
      assert.doesNotMatch(sentence.toLowerCase(), new RegExp(`\\b${word}\\b`, 'u'))
    assert.match(sentence, /2 of 20 tests on real cases failed/u)
  })

  void test('says plainly when no tests ran and nothing is reached', () => {
    const sentence = riskSentence({ ...facts, tests: { passed: 0, total: 0 }, reach: [] })
    assert.match(sentence, /no tests on real cases have run, it reaches no outside system/u)
    assert.match(riskSentence({ ...facts, reach: ['mail'] }), /one system \(mail\)/u)
  })
})

// @obligation PI-25 AC-104
void describe('PI-25 AC-104 the trust card fingerprint and making', () => {
  let fetched: ReturnType<typeof mock.method>
  beforeEach(() => {
    fetched = mock.method(globalThis, 'fetch', () =>
      Promise.reject(new Error('no host may be called')),
    )
  })
  afterEach(() => {
    mock.restoreAll()
  })

  void test('gives the same code for the same facts and release, and a new code when one fact changes', () => {
    const reordered = { ...facts, signers: [...facts.signers] }
    assert.equal(fingerprint(facts), fingerprint(reordered))
    assert.match(fingerprint(facts), /^Release v13 · [0-9a-f]{6}$/u)
    assert.notEqual(fingerprint(facts), fingerprint({ ...facts, cost_per_run_cents: 5 }))
  })

  void test('makes the image with no host call and stores nothing', async () => {
    const dir = await mkdtemp(join(tmpdir(), 'baori-card-'))
    try {
      await writeFile(join(dir, 'facts.json'), JSON.stringify(facts))
      const { io, out } = capture(dir)
      const flags = northstarFlagsOf(['--facts', 'facts.json', '--make'])
      assert.equal(await trustCardCommand(flags, io, { env: on }), 0)
      assert.match(out.join('\n'), /^<svg[\s\S]*Release v13 · [0-9a-f]{6}[\s\S]*Baori by Eliyce/u)
      assert.match(out.join('\n'), /Bo &#60;Kim&#62;/u)
      assert.deepEqual(await readdir(dir), ['facts.json'])
      assert.equal(fetched.mock.callCount(), 0)
    } finally {
      await rm(dir, { recursive: true, force: true })
    }
  })
})

// @obligation PI-25 AC-105
void describe('PI-25 AC-105 the names preview before the image', () => {
  void test('shows every name ticked before the image, and an unticked name stays off the card', async () => {
    const dir = await mkdtemp(join(tmpdir(), 'baori-card-'))
    try {
      await writeFile(join(dir, 'facts.json'), JSON.stringify(facts))
      const { io, out, err } = capture(dir)
      const flags = northstarFlagsOf(['--facts', 'facts.json', '--untick', 'Cy Dao'])
      assert.equal(await trustCardCommand(flags, io, { env: on }), 0)
      assert.deepEqual(err.slice(0, 3), [
        '[x] Ann Lee (builder)',
        '[x] Bo <Kim> (signer)',
        '[ ] Cy Dao (signer)',
      ])
      assert.deepEqual(out, [])
    } finally {
      await rm(dir, { recursive: true, force: true })
    }
    const card = makeTrustCard(facts, untick(previewNames(facts), ['Cy Dao']))
    assert.doesNotMatch(card, /Cy Dao/u)
    assert.match(card, /font-size="40">Ann Lee \(builder\)/u)
  })

  void test('refuses to untick a name that is not on the card', () => {
    assert.throws(() => untick(previewNames(facts), ['Zed']), /Zed is not a name on this card/u)
  })
})

void describe('the North Star flags and facts', () => {
  void test('keeps both features off by default', async () => {
    const { io, err } = capture(tmpdir())
    const flags = northstarFlagsOf(['--facts', 'x.json'])
    assert.equal(await riskCommand(flags, io, { env: () => undefined }), 1)
    assert.equal(await trustCardCommand(flags, io, { env: () => undefined }), 1)
    assert.match(err[0] ?? '', /Set BAORI_RISK_SENTENCE=on/u)
    assert.equal(
      flagOn(() => 'yes', NORTHSTAR_FLAGS.card),
      false,
    )
  })

  void test('prints the risk sentence when on and asks for facts when none are given', async () => {
    const dir = await mkdtemp(join(tmpdir(), 'baori-risk-'))
    try {
      await writeFile(join(dir, 'facts.json'), JSON.stringify(facts))
      const { io, out } = capture(dir)
      assert.equal(
        await riskCommand(northstarFlagsOf(['--facts', 'facts.json']), io, { env: on }),
        0,
      )
      assert.deepEqual(out, [riskSentence(facts)])
      await assert.rejects(riskCommand(northstarFlagsOf([]), io, { env: on }), /--facts <file>/u)
    } finally {
      await rm(dir, { recursive: true, force: true })
    }
  })

  void test('names the wrong field of bad facts', () => {
    const bad: [string, unknown][] = [
      ['release', { ...facts, release: '' }],
      ['date', { ...facts, date: '27 Nov' }],
      ['agent', { ...facts, agent: 1 }],
      ['tests', { ...facts, tests: { passed: 3, total: 2 } }],
      ['tests', { ...facts, tests: { passed: 1 } }],
      ['tests', { ...facts, tests: undefined }],
      ['reach', { ...facts, reach: 'mail' }],
      ['cost_per_run_cents', { ...facts, cost_per_run_cents: -1 }],
      ['builder', { ...facts, builder: ' ' }],
      ['signers', { ...facts, signers: [1] }],
    ]
    for (const [field, raw] of bad)
      assert.throws(() => readFacts(raw), new RegExp(`valid ${field}\\.`, 'u'))
    assert.throws(() => readFacts(null), /valid release/u)
    assert.deepEqual(northstarFlagsOf(['--untick']).untick, [''])
  })
})

// @obligation AC-1604
void describe('AC-1604 the trust card wraps long text', () => {
  void test('AC-1604: a long risk sentence and a long name wrap into tspans inside the card and the height grows', () => {
    const short = makeTrustCard(facts, previewNames(facts))
    const longFacts: ReleaseFacts = {
      ...facts,
      builder: 'A Very Long Builder Name '.repeat(6).trim(),
      reach: ['mail', 'stripe', 'twilio', 'whatsapp', 'calendar', 'a-very-long-system-name-here'],
    }
    const long = makeTrustCard(longFacts, previewNames(longFacts))
    const heightOf = (svg: string): number => Number(/height="(\d+)"/u.exec(svg)?.[1])
    assert.ok(heightOf(long) > heightOf(short))
    assert.ok((long.match(/<tspan/gu) ?? []).length > (short.match(/<tspan/gu) ?? []).length)
    assert.match(long, /Baori by Eliyce/u)
  })
})

// @obligation AC-11
void test('AC-11: a facts file that is not JSON, or not there, gets one sentence that names the file and the fault', async () => {
  const dir = await mkdtemp(join(tmpdir(), 'baori-facts-'))
  try {
    await writeFile(join(dir, 'broken.json'), '{"release": v13')
    const said = async (file: string): Promise<string> => {
      const { io } = capture(dir)
      const refused = riskCommand(northstarFlagsOf(['--facts', file]), io, { env: on })
      return refused.then(
        () => 'nothing was refused',
        (error: unknown) => (error as Error).message,
      )
    }
    assert.equal(
      await said('broken.json'),
      'The release facts file broken.json is not valid JSON. Write it as one JSON object, then run the command again.',
    )
    assert.equal(
      await said('none.json'),
      'The release facts file none.json cannot be read. Check the path after --facts, then run the command again.',
    )
  } finally {
    await rm(dir, { recursive: true, force: true })
  }
})
