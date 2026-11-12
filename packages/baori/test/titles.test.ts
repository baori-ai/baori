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
  ['MailedApprover', 'When order total is over 5, sara.Lee@acme.example approves'],
  ['AddressFirst', 'sara.Lee@acme.example approves'],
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

const tried: readonly (readonly [string, string, string])[] = [
  ['TriesOne', 'order', 'Find order'],
  ['TriesTwo', 'order', 'Find order, 2 tries'],
  ['DefaultRetry', 'order', 'Find order'],
  ['WithFallback', 'untitled', 'Untitled, or look up the order'],
  ['CapitalsFallback', 'untitled', 'Untitled, or VIP check'],
  ['TriesAndFallback', 'order', 'Find order, 2 tries, or look up the order'],
  ['CodeStepTries', 'untitled', 'Untitled, or look up the order'],
  ['SubAgentTries', 'helped', 'Help out'],
  ['TitleBesideBoth', 'untitled', 'Mine'],
]

for (const [name, id, title] of tried) {
  void test(`AC-14: the step of ${name} is titled ${title}`, async () => {
    const plan = await sentences(name)
    assert.equal(plan.steps.find((found) => found.id === id)?.title, title)
  })
}

void test('AC-14: an AI step says no tries, since its plan step has no retry', async () => {
  assert.equal((await words('AiStepTries')).steps[1]?.title, 'Guess')
})

void test('AC-14: a sub-agent line names no fallback the plan leaves out', async () => {
  const line = (await sentences('SubAgentFallback')).steps[0]
  assert.equal(Reflect.get(line, 'orUse'), undefined)
  assert.equal(line.title, 'Help out')
})

void test('AC-14: a lookup keeps its default retry and says nothing of it', async () => {
  const lookup = (await sentences('DefaultRetry')).steps[0]
  assert.ok(lookup.kind === 'tool')
  assert.equal(lookup.retry?.tries, 3)
  assert.equal(lookup.title, 'Find order')
})

void test('AC-14: the fallback step keeps its own plain title', async () => {
  const owner = (await sentences('TriesAndFallback')).steps[0]
  assert.ok(owner.kind === 'tool')
  assert.equal(owner.orUse?.title, 'Look up the order')
})

void test('AC-18: a flow other than the refund flow follows the same rules', async () => {
  const plan = await compile('flows/happy.ts', 'Happy')
  const titleOf = (id: string): string | undefined =>
    plan.steps.find((found) => found.id === id)?.title
  assert.deepEqual(['unlessKind', 'lookups', 'shown', 'lead', 'payment'].map(titleOf), [
    'Stop unless it is a refund',
    'Find order and person',
    'When order total is at least 50, lead approves within 4 hours',
    'When the lead wants it, lead approves',
    'Pay back, 5 tries, or pay later',
  ])
})

void test('AC-10: a duplicate id names the line by its plain title', async () => {
  const message = await refuses(sentences('DuplicateWithTries'), 'duplicate-key')
  assert.match(message, /\("Find order", key order\)/)
})

void test('AC-10: a refused .when on a step with a fallback names its plain title', async () => {
  const message = await refuses(sentences('RefusedWhenWithFallback'), 'unreadable-condition')
  assert.match(message, /\("Untitled", key untitled\)/)
})

void test('AC-6: a condition with an optional read reads as words', async () => {
  const gate = await gateOf('OptionalRead')
  assert.equal(gate?.title, 'Stop unless order id is not set or person name is set')
})

void test('AC-12: a string with an escape is refused rather than read altered', async () => {
  await refuses(words('EscapedString'), 'unreadable-condition')
})

void test('AC-6: a mix with brackets is refused', async () => {
  await refuses(words('MixedWithBrackets'), 'unreadable-condition')
})

for (const name of ['Nothing', 'Helper', 'Block', 'Plain', 'Closure', 'CallRight']) {
  void test(`AC-12: a ${name} condition with no label is refused`, async () => {
    const message = await refuses(words(`Unlabelled${name}`), 'unreadable-condition')
    assert.match(
      message,
      /has a condition too complicated to say in plain words\. Write the words yourself: \.when\('\.\.\.', \(c\) => \.\.\.\)\.$/,
    )
  })

  void test(`AC-12: a ${name} condition with a label compiles and uses it`, async () => {
    const line = (await words(`Labelled${name}`)).steps[1]
    assert.equal(line?.condition?.label, 'in words')
  })
}

for (const name of ['UnreadableNotify', 'UnreadableSubAgent']) {
  void test(`AC-12: an unreadable condition stops the build on ${name}`, async () => {
    await refuses(words(name), 'unreadable-condition')
  })
}
