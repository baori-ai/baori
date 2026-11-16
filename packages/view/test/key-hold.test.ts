import assert from 'node:assert/strict'
import { test } from 'node:test'

import { createApi, GuardRefusal } from '../src/data/api.js'
import { KeyHold, keyHold, tabStoreOf, type TabStore } from '../src/data/key-hold.js'
import { DEV_KEY } from '../src/data/key.js'

const refusal =
  'This call needs a valid key. Ask the project owner for one, or make one with baori key:create.'

class Tab implements TabStore {
  readonly held = new Map<string, string>()
  getItem(name: string): string | null {
    return this.held.get(name) ?? null
  }
  setItem(name: string, value: string): void {
    this.held.set(name, value)
  }
  removeItem(name: string): void {
    this.held.delete(name)
  }
}

/** A guard in live mode: only the operator key passes. */
const liveGuard = (sent: { url: string; auth: string }[]) => (url: string, init?: RequestInit) => {
  const auth = (init?.headers as Record<string, string>).authorization ?? ''
  sent.push({ url, auth })
  const body =
    auth === 'Bearer ops-key' ? { agents: [], mode: 'live', allowRemote: true } : { error: refusal }
  return Promise.resolve(
    new Response(JSON.stringify(body), { status: auth === 'Bearer ops-key' ? 200 : 401 }),
  )
}

void test('AC-41: on a live guard the dev key is refused, the page asks once, and sends the given key', async () => {
  const sent: { url: string; auth: string }[] = []
  const tab = new Tab()
  const hold = new KeyHold(tab)
  const heard: unknown[] = []
  hold.listen((state) => heard.push(state))
  const api = createApi(liveGuard(sent), hold)
  await assert.rejects(api.agents(), GuardRefusal)
  assert.equal(sent[0]?.auth, `Bearer ${DEV_KEY}`)
  assert.deepEqual(hold.status(), { asking: true, sentence: refusal })
  hold.give(' ops-key ')
  assert.deepEqual(hold.status(), { asking: false })
  await api.agents()
  assert.equal(sent.at(-1)?.auth, 'Bearer ops-key')
  assert.deepEqual([...tab.held.entries()], [['baori.key', 'ops-key']])
  assert.ok(sent.every(({ url }) => !url.includes('key')))
  assert.equal(heard.length, 2)
})

void test('AC-41: a 401 for a held key forgets it and asks again with the refusal', async () => {
  const tab = new Tab()
  tab.setItem('baori.key', 'old-key')
  const hold = new KeyHold(tab)
  assert.equal(hold.current(), 'old-key')
  await assert.rejects(createApi(liveGuard([]), hold).runs(), GuardRefusal)
  assert.equal(tab.getItem('baori.key'), null)
  assert.deepEqual(hold.status(), { asking: true, sentence: refusal })
  const stop = hold.listen(() => undefined)
  stop()
})

void test('FR-98: with no tab store the dev key is held in memory only', () => {
  assert.equal(new KeyHold().current(), DEV_KEY)
  const hold = new KeyHold()
  hold.give('k')
  assert.equal(hold.current(), 'k')
})

void test('FR-98: the page holds its key in sessionStorage only, where the page has it', () => {
  const tab = new Tab()
  assert.equal(tabStoreOf({ sessionStorage: tab }), tab)
  assert.equal(tabStoreOf({}), undefined)
  assert.equal(keyHold(), keyHold())
})

void test('AC-23: a key refused while it is tried leaves the page asking with the sentence', () => {
  const hold = new KeyHold(new Tab())
  const heard: unknown[] = []
  hold.listen((state) => heard.push(state))
  hold.hold('wrong-key')
  hold.refused(refusal)
  hold.settle()
  assert.deepEqual(heard, [{ asking: true, sentence: refusal }])
  assert.deepEqual(hold.status(), { asking: true, sentence: refusal })
  hold.hold('ops-key')
  hold.settle()
  assert.deepEqual(hold.status(), { asking: false })
  assert.equal(hold.current(), 'ops-key')
})
