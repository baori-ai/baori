import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import { stopLeftovers, type Dev } from './cli-harness.js'
import {
  account,
  calls,
  leadsCopy,
  named,
  outputOf,
  playLeads,
  runs,
  signedDelivery,
  type Leads,
} from './connectors/lead-follow-up.js'
import type { StreamEvent } from './worker-harness.js'

let copy: ReturnType<typeof leadsCopy>
let dev: Dev
let lead: Leads
let base = ''

const robin = {
  name: 'Robin',
  email: 'robin.example@example.com',
  message: 'Could you send a price list for two ovens?',
  receivedAt: '2026-01-06T10:00:00.000Z',
}
const draft =
  'Hi Robin, thanks for your message. We would be glad to help; shall we set up a short call this week?'

/** The email as it leaves: the first message of a conversation says at its top that an AI agent wrote it. */
const words = 'This is an AI agent, not a person.'
const mailed = `${words}\n\n${draft}`

const sent = (seen: readonly StreamEvent[]): number => named(seen, 'write.sent').length
const subject = 'Thanks for getting in touch'

/** What the send-mail step was given: the subject and body that left, beside the recipient. */
const sentInput = (seen: readonly StreamEvent[]): { subject?: string; body?: string } | undefined =>
  (
    seen.find((event) => event.type === 'STEP_STARTED' && event.stepName === 'sent') as
      { input?: { subject?: string; body?: string } } | undefined
  )?.input
const stopped = (seen: readonly StreamEvent[]): string =>
  JSON.stringify(named(seen, 'gate.stopped').map(({ value }) => value?.action))

const stopper = (id: string): object => ({
  id,
  path: id,
  kind: 'approval',
  title: 'Sales lead approves within 7 days',
})

before(async () => {
  copy = leadsCopy()
  dev = await playLeads(copy.root)
  const api = dev.value(/Run API: (\S+)/u)
  base = api.replace(/\/api\/runs$/u, '')
  lead = runs(api)
})

after(async () => {
  process.kill(-(dev.child.pid ?? 0), 'SIGINT')
  await dev.ended
  stopLeftovers()
  copy.drop()
})

void test('AC-24, AC-28: with no key a lead is looked up, drafted, sent once after its approval, and noted after the second, each as approved', async () => {
  const url = await lead.start(robin)
  const first = await lead.until(url, 1)
  assert.deepEqual(calls(first), [['hubspot/get-contact', 'executed']])
  const [send] = named(first, 'approval.requested')
  assert.deepEqual(send?.value?.shows, {
    recipient: robin.email,
    subject,
    draft,
    'baori.addressees': [
      { label: 'From', names: ['sales@example.com'], text: 'sales@example.com' },
      { label: 'To', names: [robin.email], text: robin.email },
      { label: 'Cc', names: [], text: 'nobody named' },
      { label: 'Message starts with', names: [], text: words },
    ],
  })
  assert.equal(sent(first), 0)
  await lead.answer(url, 'approved')
  const second = await lead.until(url, 2)
  assert.equal(sent(second), 1)
  const mail = outputOf(second, 'sent') as Record<string, unknown>
  assert.deepEqual(
    [mail.from, mail.to, mail.subject],
    ['sales@example.com', [robin.email], subject],
  )
  assert.match(String(mail.id), /^<fake-\d+@example\.com>$/u)
  assert.deepEqual([sentInput(second)?.subject, sentInput(second)?.body], [subject, mailed])
  const note = named(second, 'approval.requested')[1]
  assert.deepEqual(note?.value?.shows, { contact: '501', note: `Follow-up sent: ${draft}` })
  assert.equal(calls(second).length, 2)
  await lead.answer(url, 'approved')
  const whole = await lead.whole(url)
  assert.deepEqual(calls(whole).slice(2), [['hubspot/create-note', 'executed']])
  assert.equal(sent(whole), 2)
  const written = outputOf(whole, 'note') as { properties: { hs_note_body: string } }
  assert.equal(written.properties.hs_note_body, `Follow-up sent: ${draft}`)
  assert.equal((written.properties as { hs_timestamp?: string }).hs_timestamp, robin.receivedAt)
  assert.equal(whole.at(-1)?.outcome, 'completed')
  const result = whole.at(-1)?.result as { contactId: string; sentTo: string }
  assert.deepEqual([result.contactId, result.sentTo], ['501', robin.email])
})

void test('AC-26: a lead with no email and no contact id, no matching contact, or a contact with no email ends with its reason and no draft or approval', async () => {
  for (const [input, reason] of [
    [{ name: 'Nobody', message: 'Hello.' }, /no email and no contact id/u],
    [{ name: 'Lee', email: 'lee.unknown@example.com' }, /No HubSpot contact matches this lead/u],
    [{ name: 'Kim', contactId: '503' }, /This HubSpot contact has no email/u],
  ] as const) {
    const whole = await lead.whole(await lead.start(input))
    assert.match(stopped(whole), reason)
    assert.equal(outputOf(whole, 'draft'), undefined)
    assert.equal(named(whole, 'approval.requested').length, 0)
    assert.equal(sent(whole), 0)
  }
})

void test('AC-28: a handed-in lead with no time and no events is noted at the time of its own run', async () => {
  const url = await lead.start({ ...robin, receivedAt: undefined })
  await lead.until(url, 1)
  await lead.answer(url, 'approved')
  await lead.until(url, 2)
  await lead.answer(url, 'approved')
  const whole = await lead.whole(url)
  const written = outputOf(whole, 'note') as { properties: { hs_timestamp: string } }
  const { sentAt } = outputOf(whole, 'sent') as { sentAt: string }
  assert.equal(written.properties.hs_timestamp, sentAt)
  assert.ok(Date.parse(sentAt) > Date.parse('2026-01-01T00:00:00.000Z'), sentAt)
})

void test('AC-27: a declined send sends nothing and writes no note', async () => {
  const url = await lead.start(robin)
  await lead.until(url, 1)
  await lead.answer(url, 'declined')
  const whole = await lead.whole(url)
  assert.equal(sent(whole), 0)
  assert.deepEqual(calls(whole), [['hubspot/get-contact', 'executed']])
  assert.equal(whole.at(-1)?.outcome, 'stopped')
  assert.deepEqual(whole.at(-1)?.stoppedBy, stopper('sendFollowUp'))
})

void test('AC-27: a declined note after the send leaves the send recorded once, writes no note, and the run says so', async () => {
  const url = await lead.start(robin)
  await lead.until(url, 1)
  await lead.answer(url, 'approved')
  await lead.until(url, 2)
  await lead.answer(url, 'declined')
  const whole = await lead.whole(url)
  assert.equal(sent(whole), 1)
  assert.notEqual(outputOf(whole, 'sent'), undefined)
  assert.deepEqual(calls(whole), [
    ['hubspot/get-contact', 'executed'],
    ['mail/send-mail', 'executed'],
  ])
  assert.equal(whole.at(-1)?.outcome, 'stopped')
  assert.deepEqual(whole.at(-1)?.stoppedBy, stopper('saveNote'))
  assert.equal(whole.at(-2)?.error, 'declined by jo')
})

/** A HubSpot contact.creation event of the example's account for one contact. */
const created = (eventId: number, objectId: number): object => ({
  eventId,
  subscriptionType: 'contact.creation',
  portalId: account,
  objectId,
  occurredAt: 1767693600000,
})

/** The run ids a webhook delivery was answered with. */
const runIdsOf = async (answered: Response): Promise<string[]> =>
  ((await answered.json()) as { runIds: string[] }).runIds

void test('AC-25: a signed contact event starts one run for its contact, and a tampered or unsigned delivery is refused', async () => {
  const events = [created(7001, 501)]
  const signed = signedDelivery(base, events)
  const answered = await fetch(signed.url, signed.init)
  assert.equal(answered.status, 202)
  const [runId = ''] = await runIdsOf(answered)
  const url = `${base}/api/runs/${runId}/events`
  const first = await lead.until(url, 1)
  assert.deepEqual(calls(first), [['hubspot/get-contact', 'executed']])
  assert.equal((outputOf(first, 'contact') as { id: string }).id, '501')
  const again = await fetch(signed.url, signed.init)
  assert.deepEqual(await runIdsOf(again), [runId])
  const tampered = { ...signed.init, body: JSON.stringify([{ ...events[0], objectId: 502 }]) }
  assert.equal((await fetch(signed.url, tampered)).status, 401)
  const unsigned = { ...signed.init, headers: { 'content-type': 'application/json' } }
  assert.equal((await fetch(signed.url, unsigned)).status, 401)
  const wrong = signedDelivery(base, events, 'not-the-client-secret')
  assert.equal((await fetch(wrong.url, wrong.init)).status, 401)
})

void test('AC-22, AC-47: one delivery of three new leads starts three runs, each for its contact, and replaying it starts none', async () => {
  const signed = signedDelivery(base, [created(7101, 502), created(7102, 501), created(7103, 503)])
  const answered = await fetch(signed.url, signed.init)
  assert.equal(answered.status, 202)
  const runIds = await runIdsOf(answered)
  assert.equal(runIds.length, 3)
  const contacts = await Promise.all(
    runIds.map(async (runId) => {
      const seen = await lead.until(`${base}/api/runs/${runId}/events`, 1)
      assert.deepEqual(calls(seen), [['hubspot/get-contact', 'executed']])
      return (outputOf(seen, 'contact') as { id: string }).id
    }),
  )
  assert.deepEqual(contacts, ['502', '501', '503'])
  const replayed = await fetch(signed.url, signed.init)
  assert.equal(replayed.headers.get('Idempotent-Replayed'), 'true')
  assert.deepEqual(await runIdsOf(replayed), runIds)
  const other = signedDelivery(base, [{ ...created(7104, 501), portalId: account + 1 }])
  assert.equal((await fetch(other.url, other.init)).status, 403)
})

void test("AC-37: the approved follow-up is sent once through @baori/connector-email's fake, and the note is saved after it", async () => {
  const url = await lead.start(robin)
  await lead.until(url, 1)
  await lead.answer(url, 'approved')
  await lead.until(url, 2)
  await lead.answer(url, 'approved')
  const whole = await lead.whole(url)
  assert.deepEqual(calls(whole), [
    ['hubspot/get-contact', 'executed'],
    ['mail/send-mail', 'executed'],
    ['hubspot/create-note', 'executed'],
  ])
  assert.equal(sent(whole), 2)
  const mail = outputOf(whole, 'sent') as { from: string; to: string[]; subject: string }
  assert.deepEqual(
    [mail.from, mail.to, mail.subject],
    ['sales@example.com', [robin.email], subject],
  )
  assert.deepEqual([sentInput(whole)?.subject, sentInput(whole)?.body], [subject, mailed])
})
