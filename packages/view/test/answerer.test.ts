import assert from 'node:assert/strict'
import { test } from 'node:test'

import { heldName, holdName } from '../src/data/answerer.js'
import type { TabStore } from '../src/data/key-hold.js'

const tab = (): TabStore & { readonly held: Map<string, string> } => {
  const held = new Map<string, string>()
  return {
    held,
    getItem: (name) => held.get(name) ?? null,
    setItem: (name, value) => {
      held.set(name, value)
    },
    removeItem: (name) => {
      held.delete(name)
    },
  }
}

void test('FR-1: the approvers name is asked once and kept for the tab, trimmed', () => {
  const store = tab()
  assert.equal(heldName(store), '')
  holdName('  sara ', store)
  assert.equal(heldName(store), 'sara')
  assert.deepEqual([...store.held.keys()], ['baori.answerer'])
})

void test('FR-1: a page with no tab store asks every time and keeps nothing', () => {
  holdName('sara', undefined)
  assert.equal(heldName(undefined), '')
})
