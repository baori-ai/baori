import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { followUpProofs } from './model-driver-follow-ups/proofs.js'
import { laterFollowUpProofs } from './model-driver-follow-ups/proofs-later.js'

const assertFollowUpProven = (criterion: string): void => {
  const list = followUpProofs[criterion] ?? laterFollowUpProofs[criterion] ?? []
  assert.ok(list.length > 0, `follow-ups ${criterion} names no test`)
  for (const [file, name] of list) {
    assert.ok(
      readFileSync(file, 'utf8').includes(name),
      `follow-ups ${criterion}: ${file} has no ${name}`,
    )
  }
}

void test('follow-ups AC-1: the proof is named by an existing test', () => {
  assertFollowUpProven('AC-1')
})
void test('follow-ups AC-2: the proof is named by an existing test', () => {
  assertFollowUpProven('AC-2')
})
void test('follow-ups AC-3: the proof is named by an existing test', () => {
  assertFollowUpProven('AC-3')
})
void test('follow-ups AC-4: the proof is named by an existing test', () => {
  assertFollowUpProven('AC-4')
})
void test('follow-ups AC-5: the proof is named by an existing test', () => {
  assertFollowUpProven('AC-5')
})
void test('follow-ups AC-6: the proof is named by an existing test', () => {
  assertFollowUpProven('AC-6')
})
void test('follow-ups AC-7: the proof is named by an existing test', () => {
  assertFollowUpProven('AC-7')
})
void test('follow-ups AC-8: the proof is named by an existing test', () => {
  assertFollowUpProven('AC-8')
})
void test('follow-ups AC-9: the proof is named by an existing test', () => {
  assertFollowUpProven('AC-9')
})
void test('follow-ups AC-10: the proof is named by an existing test', () => {
  assertFollowUpProven('AC-10')
})
void test('follow-ups AC-11: the proof is named by an existing test', () => {
  assertFollowUpProven('AC-11')
})
void test('follow-ups AC-12: the proof is named by an existing test', () => {
  assertFollowUpProven('AC-12')
})
void test('follow-ups AC-13: the proof is named by an existing test', () => {
  assertFollowUpProven('AC-13')
})
void test('follow-ups AC-14: the proof is named by an existing test', () => {
  assertFollowUpProven('AC-14')
})
void test('follow-ups AC-15: the proof is named by an existing test', () => {
  assertFollowUpProven('AC-15')
})
void test('follow-ups AC-16: the proof is named by an existing test', () => {
  assertFollowUpProven('AC-16')
})
void test('follow-ups AC-17: the proof is named by an existing test', () => {
  assertFollowUpProven('AC-17')
})
void test('follow-ups AC-18: the proof is named by an existing test', () => {
  assertFollowUpProven('AC-18')
})
void test('follow-ups AC-19: the proof is named by an existing test', () => {
  assertFollowUpProven('AC-19')
})
void test('follow-ups AC-20: the proof is named by an existing test', () => {
  assertFollowUpProven('AC-20')
})
void test('follow-ups AC-21: the proof is named by an existing test', () => {
  assertFollowUpProven('AC-21')
})
void test('follow-ups AC-22: the proof is named by an existing test', () => {
  assertFollowUpProven('AC-22')
})
void test('follow-ups AC-23: the proof is named by an existing test', () => {
  assertFollowUpProven('AC-23')
})
void test('follow-ups AC-24: the proof is named by an existing test', () => {
  assertFollowUpProven('AC-24')
})
void test('follow-ups AC-25: the proof is named by an existing test', () => {
  assertFollowUpProven('AC-25')
})
void test('follow-ups AC-26: the proof is named by an existing test', () => {
  assertFollowUpProven('AC-26')
})
void test('follow-ups AC-27: the proof is named by an existing test', () => {
  assertFollowUpProven('AC-27')
})
void test('follow-ups AC-28: the proof is named by an existing test', () => {
  assertFollowUpProven('AC-28')
})
void test('follow-ups AC-29: the proof is named by an existing test', () => {
  assertFollowUpProven('AC-29')
})
void test('follow-ups AC-30: the proof is named by an existing test', () => {
  assertFollowUpProven('AC-30')
})
void test('follow-ups AC-31: the proof is named by an existing test', () => {
  assertFollowUpProven('AC-31')
})
void test('follow-ups AC-32: the proof is named by an existing test', () => {
  assertFollowUpProven('AC-32')
})
void test('follow-ups AC-33: the proof is named by an existing test', () => {
  assertFollowUpProven('AC-33')
})
void test('follow-ups AC-34: the proof is named by an existing test', () => {
  assertFollowUpProven('AC-34')
})
void test('follow-ups AC-35: the proof is named by an existing test', () => {
  assertFollowUpProven('AC-35')
})
void test('follow-ups AC-36: the proof is named by an existing test', () => {
  assertFollowUpProven('AC-36')
})
