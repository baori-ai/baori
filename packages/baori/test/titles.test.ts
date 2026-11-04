import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Plan, Step } from '@baori/contract'

import { compile, refuses } from './__fixtures__/compile.js'

const words = (name: string): Promise<Plan> => compile('flows/words.ts', name)
const gateOf = async (name: string): Promise<Step | undefined> =>
  (await words(name)).steps.find((step) => step.kind === 'gate')

const described: readonly (readonly [string, string, string])[] = [
  ['DescribedGate', 'a described boolean', 'it looks clean'],
  ['PlainBooleanGate', 'a boolean with no description', 'check is ok'],
  ['BlankDescribedGate', 'a boolean with a blank description', 'check is blank'],
  ['DescribedStringGate', 'a described string', 'check note is set'],
  ['NegatedDescribedGate', 'a described boolean under !', 'check is not clean'],
  ['NegatedStringGate', 'a string under !', 'check note is not set'],
  ['OneSegmentGate', 'a boolean of one segment', 'flag'],
  ['NegatedOneSegmentGate', 'a boolean of one segment under !', 'not flag'],
  ['DescribedPartGate', 'a described boolean in a compound', 'it looks clean and check is ok'],
]

for (const [name, what, reads] of described) {
  void test(`AC-13: ${what} reads as ${reads} in title and label alike`, async () => {
    const gate = await gateOf(name)
    assert.equal(gate?.title, `Stop unless ${reads}`)
    assert.equal(gate.condition?.label, `unless ${reads}`)
  })
}

const gates: readonly (readonly [string, string, string])[] = [
  [
    'HandOverGate',
    'Stop unless order total is over 1, otherwise hand it to fraud team',
    'unless order total is over 1',
  ],
  [
    'LabelledHandOverGate',
    'Stop unless it is large, otherwise hand it to fraud team',
    'it is large',
  ],
  ['OrStopGate', 'Stop unless order total is over 1', 'unless order total is over 1'],
  ['PlainGate', 'Stop unless order total is over 1', 'unless order total is over 1'],
  ['TitledGate', 'Keep it small', 'unless order total is over 1'],
]

for (const [name, title, label] of gates) {
  void test(`AC-15: the gate ${name} is titled ${title} and its label has no clause`, async () => {
    const gate = await gateOf(name)
    assert.equal(gate?.title, title)
    assert.equal(gate.condition?.label, label)
  })
}

void test('AC-10: an unreadable gate is named Stop and told to use stopUnless', async () => {
  const message = await refuses(words('UnreadableGate'), 'unreadable-condition')
  assert.equal(
    message,
    'stopUnless on line 2 of the UnreadableGate flow ("Stop", key unlessOrderTotal) has a ' +
      'condition too complicated to say in plain words. Write the words yourself: ' +
      ".stopUnless('...', (c) => ...).",
  )
})

const sentences = (name: string): Promise<Plan> => compile('flows/sentences.ts', name)
const firstApproval = async (name: string): Promise<Step | undefined> =>
  (await sentences(name)).steps.find((step) => step.kind === 'approval')

const approvals: readonly (readonly [string, string])[] = [
  ['OneApprover', 'Support lead approves'],
  ['TwoApprovers', 'Support lead and finance approve'],
  ['OneOfTwo', 'A or b approves'],
  ['OneOfThree', 'A, b or c approves'],
  ['SomeOfThree', '2 of a, b and c approve'],
  ['WithinADay', 'Support lead approves within a day'],
  ['MailedApprover', 'When order total is over 5, Sara.Lee@acme.example approves'],
  ['FromManifest', 'First lead and second lead approve within a day'],
  ['WrittenTitle', 'The lead signs off'],
  ['WrittenTitleWhen', 'The lead signs off when order total is over 5'],
]

for (const [name, title] of approvals) {
  void test(`AC-8: the approval of ${name} is titled ${title}`, async () => {
    assert.equal((await firstApproval(name))?.title, title)
  })
}

void test('AC-8: an approval with no approvers keeps its refusal', async () => {
  await refuses(compile('flows/rules.ts', 'noApprovers'), 'no-approvers')
})

void test('AC-8: an unreadable condition is refused before missing approvers', async () => {
  await refuses(sentences('UnreadableBeforeNoApprovers'), 'unreadable-condition')
})

const groups: readonly (readonly [string, string])[] = [
  ['OneEntry', 'Look up the order'],
  ['TwoEntries', 'Look up the order and customer, if you can'],
  ['ThreeEntries', 'Look up the order, price and customer, if you can'],
  ['NothingShared', 'Look up the order and untitled'],
  ['SameTitles', 'Look up the order and order'],
  ['KeepsCapitals', 'Untitled and VIP check'],
  ['TitledGroup', 'Gather'],
]

for (const [name, title] of groups) {
  void test(`AC-9: the group of ${name} is titled ${title}`, async () => {
    assert.equal((await sentences(name)).steps[0].title, title)
  })
}

void test('AC-9: a group with no entries is still refused by the plan check', async () => {
  await refuses(sentences('NoEntries'), 'invalid-plan')
})
